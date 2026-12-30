package gitserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// RegisterWriteControl exposes native writes and merge previews only on the private control mux.
func (s *Server) RegisterWriteControl(mux *http.ServeMux) {
	registerWrite(s, mux, "branches", func(ctx context.Context, r delivery.Repository, _ string, m delivery.BranchMutation) (bool, error) {
		return true, s.disk.CreateBranch(ctx, r, m.Name, m.StartRef)
	})
	registerWrite(s, mux, "branches/delete", func(ctx context.Context, r delivery.Repository, _ string, m delivery.BranchMutation) (bool, error) {
		return true, s.disk.DeleteBranch(ctx, r, m.Name, m.ExpectedOID)
	})
	registerWrite(s, mux, "tags", func(ctx context.Context, r delivery.Repository, _ string, m delivery.TagMutation) (bool, error) {
		return true, s.disk.CreateTag(ctx, r, m)
	})
	registerWrite(s, mux, "tags/delete", func(ctx context.Context, r delivery.Repository, _ string, m delivery.TagMutation) (bool, error) {
		return true, s.disk.DeleteTag(ctx, r, m.Name, m.ExpectedOID)
	})
	registerWrite(s, mux, "web-commit", func(ctx context.Context, r delivery.Repository, _ string, m delivery.WebCommitRequest) (delivery.WebCommitResult, error) {
		return s.disk.ApplyWebCommit(ctx, r, m)
	})
	registerWrite(s, mux, "cherry-pick", func(ctx context.Context, r delivery.Repository, _ string, m delivery.CherryPickRequest) (delivery.CherryPickResult, error) {
		return s.disk.CherryPick(ctx, r, m)
	})
	registerWrite(s, mux, "merge-check", func(ctx context.Context, r delivery.Repository, _ string, m gitlocal.MergeCheckRequest) (gitlocal.MergeCheckResponse, error) {
		preview, err := s.disk.CheckMerge(ctx, r, m.BaseRef, m.HeadRef)
		return gitlocal.MergeCheckResponse{MergeCheckResult: preview, RawConflictFiles: rawConflictFiles(preview.ConflictFiles)}, err
	})
	registerWrite(s, mux, "merge", func(ctx context.Context, r delivery.Repository, actor string, m delivery.MergeRequest) (delivery.MergeResult, error) {
		return s.disk.MergePullRequest(ctx, r, m, s.recordCandidate(r, actor, m))
	})
	registerWrite(s, mux, "revert", func(ctx context.Context, r delivery.Repository, _ string, m delivery.RevertRequest) (delivery.RevertResult, error) {
		return s.disk.RevertCommit(ctx, r, m)
	})
}

func registerWrite[In, Out any](s *Server, mux *http.ServeMux, op string, run func(context.Context, delivery.Repository, string, In) (Out, error)) {
	write := op != "merge-check"
	var limit int64 = 1 << 20
	if op == "web-commit" {
		limit = 16 << 20
	}
	mux.HandleFunc("POST /v1/repos/{workspace}/{repo}/"+op, func(w http.ResponseWriter, req *http.Request) {
		ws, repo := req.PathValue("workspace"), req.PathValue("repo")
		if _, err := id.ParseWorkspace(ws); err != nil || !id.ValidRepository(repo) || req.URL.RawQuery != "" {
			browseError(w, gitexec.ErrInvalidQuery)
			return
		}
		ctx, cancel := context.WithTimeout(req.Context(), 12*time.Second)
		defer cancel()
		if !write {
			done, ok := s.watchRead(cancel, requestConn(req))
			if !ok {
				controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Git hosting is draining.")
				return
			}
			defer done()
		}
		// Hold admission across the live state check and receipt recovery so another
		// writer cannot invalidate either before Git verifies the expected tips.
		if !s.enter(repo, write) {
			controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Git hosting is busy or draining.")
			return
		}
		defer s.leave(repo, write)
		controller := http.NewResponseController(w)
		_ = controller.SetReadDeadline(time.Now().Add(5 * time.Second))
		_ = controller.SetWriteDeadline(time.Now().Add(14 * time.Second))
		defer func() { _ = controller.SetWriteDeadline(time.Time{}) }()
		r, err := s.store.ByID(ctx, ws, repo)
		if err != nil {
			if app, ok := apperr.As(err); ok && app.Kind == apperr.KindNotFound {
				controlError(w, http.StatusNotFound, "REPOSITORY_NOT_FOUND", "Repository not found.")
			} else {
				controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Repository lookup unavailable.")
			}
			return
		}
		if r.DeletedAt != nil {
			controlError(w, http.StatusNotFound, "REPOSITORY_NOT_FOUND", "Repository not found.")
			return
		}
		if r.State != "ready" {
			controlError(w, http.StatusConflict, "REPOSITORY_NOT_READY", "Repository is not ready.")
			return
		}
		if write && r.ArchivedAt != nil {
			controlError(w, http.StatusConflict, "REPOSITORY_ARCHIVED", "Repository is archived.")
			return
		}
		input := decodeWrite[In](w, req, limit)
		if input == nil {
			return
		}
		actor := req.Header.Get(gitlocal.ActorHeader)
		if write {
			if err = s.reconcile(ctx, r); err != nil {
				if _, ok := apperr.As(err); ok {
					writeControlError(w, err)
				} else {
					controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Push recovery unavailable.")
				}
				return
			}
			// A policy or membership change may have committed during upload or push recovery.
			if len(req.Header.Values(gitlocal.ActorHeader)) != 1 {
				browseError(w, gitexec.ErrInvalidQuery)
				return
			}
			if err = s.authorizeWrite(ctx, r, actor, op, *input); err != nil {
				writeControlError(w, err)
				return
			}
		}
		result, err := run(ctx, r, actor, *input)
		if err != nil {
			writeControlError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
}

func (s *Server) authorizeWrite(ctx context.Context, r delivery.Repository, actor, op string, input any) error {
	if _, err := id.ParseUser(actor); err != nil {
		return gitexec.ErrInvalidQuery
	}
	active, err := s.store.IsGitPrincipal(ctx, r.WorkspaceID, actor)
	if err != nil {
		return err
	}
	perms, err := delivery.RepositoryPermissions(ctx, s.store, r, actor)
	if err != nil {
		return err
	}
	action := delivery.ActionWrite
	if op == "merge" {
		action = delivery.ActionMerge
	}
	if !active || !perms[delivery.ActionRead] || !perms[action] {
		return apperr.Forbidden("FORBIDDEN", "Repository action denied.")
	}
	var branch string
	switch m := input.(type) {
	case delivery.TagMutation:
		return nil
	case delivery.MergeRequest:
		if _, err := id.ParseOperation(m.OperationID); err != nil || !id.ValidPullRequest(m.PullRequestID) {
			return gitexec.ErrInvalidQuery
		}
		if m.PolicyVersion != r.PolicyVersion {
			return apperr.Conflict("POLICY_CHANGED", "Repository policy changed.")
		}
		return nil
	case delivery.BranchMutation:
		branch = m.Name
	case delivery.WebCommitRequest:
		branch = m.Branch
	case delivery.CherryPickRequest:
		branch = m.TargetBranch
	case delivery.RevertRequest:
		branch = m.TargetBranch
		if m.CreateBranch != "" {
			branch = m.CreateBranch
		}
	default:
		return gitexec.ErrInvalidQuery
	}
	if !delivery.ValidBranch(branch) {
		return gitexec.ErrInvalidQuery
	}
	rules, err := s.store.ProtectionRules(ctx, r)
	if err != nil {
		return err
	}
	decision := delivery.EvaluateDirectRefChange(rules, delivery.DirectRefChangeInput{Branch: "refs/heads/" + branch, DefaultBranch: r.DefaultBranch, UserID: actor, Delete: op == "branches/delete"})
	if !decision.Allowed {
		v := decision.Violations[0]
		return apperr.Conflict(v.Code, v.Message)
	}
	return nil
}

func (s *Server) recordCandidate(r delivery.Repository, actor string, req delivery.MergeRequest) func(context.Context, delivery.MergeResult) error {
	return func(ctx context.Context, result delivery.MergeResult) error {
		// Candidate computation and object transfer can outlive both the policy and the actor's grant.
		current, err := s.currentWriter(ctx, r)
		if err != nil {
			return err
		}
		if !current.UpdatedAt.Equal(r.UpdatedAt) || current.PolicyVersion != r.PolicyVersion {
			return apperr.Conflict("POLICY_CHANGED", "Repository policy changed.")
		}
		if err = s.authorizeWrite(ctx, current, actor, "merge", req); err != nil {
			return err
		}
		return s.store.RecordPRMergeCandidate(ctx, current, actor, req, result)
	}
}

func (s *Server) currentWriter(ctx context.Context, r delivery.Repository) (delivery.Repository, error) {
	current, err := s.store.ByID(ctx, r.WorkspaceID, r.ID)
	if err != nil {
		return current, err
	}
	if current.RestoreOperationID != "" {
		return current, delivery.RepositoryRestoring()
	}
	if current.DeletedAt != nil || current.ArchivedAt != nil || current.State != "ready" || current.Name != r.Name {
		return current, apperr.Conflict("REPOSITORY_CHANGED", "Repository changed.")
	}
	locked, err := s.store.HasPullMirror(ctx, current)
	if err != nil {
		return current, err
	}
	if locked {
		return current, delivery.PullMirrorReadOnly()
	}
	return current, nil
}

func decodeWrite[In any](w http.ResponseWriter, req *http.Request, limit int64) *In {
	var input *In
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, limit))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&input)
	if err == nil && input != nil {
		if err = decoder.Decode(new(struct{})); errors.Is(err, io.EOF) {
			return input
		}
	}
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		controlError(w, http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE", "Git request exceeds the size limit.")
	} else {
		browseError(w, gitexec.ErrInvalidQuery)
	}
	return nil
}

// JSON replaces invalid UTF-8. Git reserves NUL as a separator, so the original
// list can travel as one byte string without changing existing JSON clients.
func rawConflictFiles(files []string) []byte {
	for _, path := range files {
		if !utf8.ValidString(path) {
			return []byte(strings.Join(files, "\x00"))
		}
	}
	return nil
}

func writeControlError(w http.ResponseWriter, err error) {
	if app, ok := apperr.As(err); ok {
		if app.Kind == apperr.KindForbidden {
			controlError(w, http.StatusForbidden, app.Code, app.Message)
			return
		}
		if app.Kind == apperr.KindConflict {
			controlError(w, http.StatusConflict, app.Code, app.Message)
			return
		}
	}
	if conflict, ok := errors.AsType[*gitexec.ConflictError](err); ok {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(gitlocal.WriteFailure{
			Error:            gitlocal.Error{Code: "MERGE_CONFLICT", Message: "Resolve conflicting files before retrying."},
			ConflictFiles:    conflict.Files,
			RawConflictFiles: rawConflictFiles(conflict.Files),
		})
		return
	}
	switch {
	case errors.Is(err, delivery.ErrLFSObjectNotFound):
		controlError(w, http.StatusConflict, "LFS_OBJECT_MISSING", "The source repository is missing required LFS objects.")
	case errors.Is(err, gitexec.ErrRefChanged):
		controlError(w, http.StatusConflict, "REF_CHANGED", "The reference changed. Reload and retry.")
	case errors.Is(err, gitexec.ErrRefExists):
		controlError(w, http.StatusConflict, "REF_EXISTS", "The reference already exists.")
	case errors.Is(err, gitexec.ErrProtectedDefaultBranch):
		controlError(w, http.StatusConflict, "PROTECTED_DEFAULT_BRANCH", "The default branch cannot be deleted.")
	case errors.Is(err, gitexec.ErrEmptyCommit):
		controlError(w, http.StatusConflict, "EMPTY_COMMIT", "The commit would make no changes.")
	case errors.Is(err, gitexec.ErrPathExists):
		controlError(w, http.StatusConflict, "PATH_EXISTS", "The path already exists.")
	case errors.Is(err, gitexec.ErrNotAFile):
		browseError(w, gitexec.ErrInvalidQuery)
	default:
		browseError(w, err)
	}
}
