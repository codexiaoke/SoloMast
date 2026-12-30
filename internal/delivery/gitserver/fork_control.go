package gitserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// RegisterForkControl mounts isolated review and fork operations only on the private socket.
func (s *Server) RegisterForkControl(mux *http.ServeMux) {
	const base = "/v1/repos/{workspace}/{repo}/"
	for _, op := range []string{"create", "sync-preview", "sync"} {
		mux.HandleFunc("POST "+base+"forks/"+op, func(w http.ResponseWriter, req *http.Request) {
			s.forkControl(w, req, op)
		})
	}
	for _, op := range []string{"snapshot", "merge-check", "merge", "diff"} {
		method := "POST "
		if op == "diff" {
			method = "GET "
		}
		mux.HandleFunc(method+base+"cross-prs/{prId}/"+op, func(w http.ResponseWriter, req *http.Request) {
			if !id.ValidPullRequest(req.PathValue("prId")) {
				browseError(w, gitexec.ErrInvalidQuery)
				return
			}
			s.forkControl(w, req, op)
		})
	}
}

func (s *Server) forkControl(w http.ResponseWriter, req *http.Request, op string) {
	ws, repo, pr := req.PathValue("workspace"), req.PathValue("repo"), req.PathValue("prId")
	if _, err := id.ParseWorkspace(ws); err != nil || !id.ValidRepository(repo) || len(req.URL.RawQuery) > 32<<10 || op != "diff" && req.URL.RawQuery != "" {
		browseError(w, gitexec.ErrInvalidQuery)
		return
	}
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(time.Now().Add(5 * time.Second))
	_ = controller.SetWriteDeadline(time.Now().Add(14 * time.Second))
	defer func() { _ = controller.SetWriteDeadline(time.Time{}) }()
	ctx, cancel := context.WithTimeout(req.Context(), 12*time.Second)
	defer cancel()

	var peerWS, peerID string
	var run func(delivery.Repository, delivery.Repository) (any, error)
	switch op {
	case "snapshot", "merge":
		in := decodeWrite[gitlocal.CrossPRRequest](w, req, 1<<20)
		if in == nil {
			return
		}
		peerWS, peerID = in.SourceWorkspaceID, in.SourceRepositoryID
		run = func(target, source delivery.Repository) (any, error) {
			return s.crossWrite(ctx, op, pr, target, source, *in)
		}
	case "diff":
		q, err := url.ParseQuery(req.URL.RawQuery)
		if err != nil || len(q["base"]) != 1 || len(q["head"]) != 1 || len(q["path"]) > 1 {
			browseError(w, gitexec.ErrInvalidQuery)
			return
		}
		run = func(target, _ delivery.Repository) (any, error) {
			return s.disk.CompareCrossRepoPRSnapshot(ctx, target, pr, delivery.CompareOptions{Base: q.Get("base"), Head: q.Get("head"), Path: q.Get("path"), ThreeDot: true})
		}
	case "merge-check":
		in := decodeWrite[gitlocal.MergeCheckRequest](w, req, 4096)
		if in == nil {
			return
		}
		run = func(target, _ delivery.Repository) (any, error) {
			check, err := s.disk.CheckCrossRepoMerge(ctx, target, pr, in.BaseRef, in.HeadRef)
			return gitlocal.MergeCheckResponse{MergeCheckResult: check, RawConflictFiles: rawConflictFiles(check.ConflictFiles)}, err
		}
	default:
		in := decodeWrite[gitlocal.ForkRequest](w, req, 4096)
		if in == nil {
			return
		}
		peerWS, peerID = in.PeerWorkspaceID, in.PeerRepositoryID
		run = func(r, peer delivery.Repository) (any, error) {
			return s.forkOperation(ctx, op, r, peer, *in)
		}
	}

	repos := []string{repo}
	// Both sides must exclude pushes while resolving or verifying live tips.
	// Historical diffs and preflight use only immutable snapshot objects.
	paired := op != "diff" && op != "merge-check"
	if paired {
		if _, err := id.ParseWorkspace(peerWS); err != nil || !id.ValidRepository(peerID) || peerID == repo {
			browseError(w, gitexec.ErrInvalidQuery)
			return
		}
		repos = append(repos, peerID)
	} else {
		done, ok := s.watchRead(cancel, requestConn(req))
		if !ok {
			controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Git hosting is draining.")
			return
		}
		defer done()
	}
	if !s.enterRepos(repos, paired) {
		controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Git hosting is busy or draining.")
		return
	}
	defer s.leaveRepos(repos, paired)
	r, err := s.store.ByID(ctx, ws, repo)
	var peer delivery.Repository
	if err == nil && paired {
		peer, err = s.store.ByID(ctx, peerWS, peerID)
	}
	if err == nil && (r.DeletedAt != nil || r.State != "ready" || paired && (peer.DeletedAt != nil || op != "create" && peer.State != "ready")) {
		err = delivery.Missing()
	}
	if err == nil && r.ArchivedAt != nil && (op == "merge" || op == "sync") {
		controlError(w, http.StatusConflict, "REPOSITORY_ARCHIVED", "Repository is archived.")
		return
	}
	if err == nil && (op == "sync" || op == "merge") {
		err = s.reconcile(ctx, r)
	}
	var result any
	if err == nil {
		result, err = run(r, peer)
	}
	if err != nil {
		if app, ok := apperr.As(err); ok && app.Kind == apperr.KindNotFound {
			controlError(w, http.StatusNotFound, "REPOSITORY_NOT_FOUND", "Repository not found.")
		} else if errors.Is(err, gitexec.ErrForkDiverged) {
			controlError(w, http.StatusConflict, "FORK_DIVERGED", "The branches have diverged.")
		} else {
			writeControlError(w, err)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (s *Server) requireRead(ctx context.Context, r delivery.Repository, actor string) error {
	if _, err := id.ParseUser(actor); err != nil {
		return gitexec.ErrInvalidQuery
	}
	ok, err := s.store.CanReadRepository(ctx, r.WorkspaceID, r.ID, actor)
	if err != nil {
		return err
	}
	if !ok {
		return delivery.Missing()
	}
	return nil
}

func (s *Server) forkOperation(ctx context.Context, op string, r, peer delivery.Repository, in gitlocal.ForkRequest) (any, error) {
	fork, upstream := r, peer
	if op == "create" {
		upstream, fork = r, peer
	}
	// A caller cannot redirect a sync to another repository or import private
	// history after the original public upstream changes visibility.
	if !fork.ForkOf(upstream) || !fork.ForkPrivateUpstream && upstream.Visibility != "public" {
		return nil, delivery.Missing()
	}
	if err := s.requireRead(ctx, upstream, in.ActorID); err != nil {
		return nil, err
	}
	if op == "create" {
		if err := upstream.CheckForkPermission(); err != nil {
			return nil, err
		}
		if _, err := id.ParseOperation(in.OperationID); err != nil || fork.State != "provisioning" || fork.OwnerID != in.ActorID || fork.Visibility != "private" {
			return nil, gitexec.ErrInvalidQuery
		}
		return true, s.disk.ForkRepository(ctx, in.OperationID, upstream, fork)
	}
	perms, err := delivery.RepositoryPermissions(ctx, s.store, fork, in.ActorID)
	if err != nil {
		return nil, err
	}
	if !perms[delivery.ActionRead] {
		return nil, delivery.Missing()
	}
	if op == "sync-preview" {
		return s.disk.PreviewSyncFork(ctx, upstream, fork, in.Branch)
	}
	if !perms[delivery.ActionWrite] {
		return nil, delivery.Missing()
	}
	rules, err := s.store.ProtectionRules(ctx, fork)
	if err != nil {
		return nil, err
	}
	decision := delivery.EvaluateDirectRefChange(rules, delivery.DirectRefChangeInput{UserID: in.ActorID, Branch: "refs/heads/" + in.Branch, DefaultBranch: fork.DefaultBranch})
	if !decision.Allowed {
		return nil, gitexec.ErrRefChanged
	}
	return s.disk.SyncForkBranch(ctx, upstream, fork, in.Branch, in.ExpectedForkOID, func(ctx context.Context) error {
		// Transfers can outlive upstream visibility, fork write grants and protection rules.
		parent, err := s.store.ByID(ctx, upstream.WorkspaceID, upstream.ID)
		if err != nil {
			return err
		}
		if parent.RestoreOperationID != "" {
			return delivery.RepositoryRestoring()
		}
		current, err := s.currentWriter(ctx, fork)
		if err != nil {
			return err
		}
		if parent.State != "ready" || parent.DeletedAt != nil || !current.ForkOf(parent) ||
			parent.Visibility != upstream.Visibility || current.Visibility != fork.Visibility ||
			!current.ForkPrivateUpstream && parent.Visibility != "public" {
			return delivery.Missing()
		}
		if err = s.requireRead(ctx, parent, in.ActorID); err != nil {
			return err
		}
		return s.authorizeWrite(ctx, current, in.ActorID, "branches/create", delivery.BranchMutation{Name: in.Branch})
	})
}

func (s *Server) crossWrite(ctx context.Context, op, pr string, target, source delivery.Repository, in gitlocal.CrossPRRequest) (any, error) {
	if source.RestoreOperationID != "" || target.RestoreOperationID != "" {
		return nil, delivery.RepositoryRestoring()
	}
	if !source.ForkOf(target) || target.Visibility == "public" && !in.ConfirmPublicContribution {
		return nil, gitexec.ErrInvalidQuery
	}
	// Repeat authorization under both leases. A maintainer may merge a contribution
	// but cannot substitute their own access for a revoked author's grant.
	if err := s.requireRead(ctx, source, in.AuthorID); err != nil {
		return nil, err
	}
	if action := delivery.ContributionAction(source, target); action != delivery.ActionRead {
		perms, err := delivery.RepositoryPermissions(ctx, s.store, source, in.AuthorID)
		if err != nil {
			return nil, err
		}
		if !perms[action] {
			return nil, delivery.Missing()
		}
	}
	if err := s.requireRead(ctx, target, in.AuthorID); err != nil {
		return nil, err
	}
	if op == "snapshot" {
		check, err := s.disk.SyncCrossRepoPRSnapshot(ctx, target, source, pr, in.TargetBranch, in.SourceBranch)
		// Only a deleted branch can fall back to the exact recorded pair, after both read checks.
		if errors.Is(err, gitexec.ErrRefNotFound) && in.ReviewedBase != "" && in.ReviewedHead != "" {
			check, err = s.disk.CheckCrossRepoMerge(ctx, target, pr, in.ReviewedBase, in.ReviewedHead)
		}
		return gitlocal.MergeCheckResponse{MergeCheckResult: check, RawConflictFiles: rawConflictFiles(check.ConflictFiles)}, err
	}
	if in.Merge == nil || in.Merge.SourceBranch != in.SourceBranch || in.Merge.TargetBranch != in.TargetBranch {
		return nil, gitexec.ErrInvalidQuery
	}
	if in.Merge.PullRequestID != pr {
		return nil, gitexec.ErrInvalidQuery
	}
	if err := s.authorizeWrite(ctx, target, in.ActorID, "merge", *in.Merge); err != nil {
		return nil, err
	}
	in.Merge.SourceSnapshot, in.Merge.ContributionAuthorID = &source, in.AuthorID
	return s.disk.MergeCrossRepoPR(ctx, target, source, pr, *in.Merge, s.recordCandidate(target, in.ActorID, *in.Merge))
}
