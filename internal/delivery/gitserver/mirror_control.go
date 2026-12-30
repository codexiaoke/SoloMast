package gitserver

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// ConfigureLFS binds URLs to the trusted public origin and uses the host's existing root handle.
// The caller owns the handle for the lifetime of Serve.
func (s *Server) ConfigureLFS(root *os.Root, base string, limit int64) error {
	if root == nil || limit <= 0 || base != "" && !validLFSBase(base) {
		return errors.New("invalid Git LFS configuration")
	}
	s.storageRoot, s.lfsBaseURL, s.lfsMaxObjectSize = root, base, limit
	s.status.LFSEnabled = base != ""
	return nil
}

func (s *Server) registerMirrorControl(mux *http.ServeMux) {
	const base = "/v1/repos/{workspace}/{repo}/"
	mux.HandleFunc("POST "+base+"mirrors/sync", s.maintenance)
	mux.HandleFunc("GET "+base+"lfs/status", s.maintenance)
	mux.HandleFunc("POST "+base+"lfs/gc", s.maintenance)
}

// A status report must see the same refs for the pointer scan and the byte count.
// Ordinary clone and browse traffic can still run concurrently.
func (s *Server) stableRead(repo string) (func(), bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writers[repo] {
		return nil, false
	}
	s.stableReads[repo]++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.stableReads[repo]--
		if s.stableReads[repo] == 0 {
			delete(s.stableReads, repo)
		}
	}, true
}

func (s *Server) maintenance(w http.ResponseWriter, req *http.Request) {
	ws, repo := req.PathValue("workspace"), req.PathValue("repo")
	if _, err := id.ParseWorkspace(ws); err != nil || !id.ValidRepository(repo) || req.URL.RawQuery != "" {
		controlError(w, 400, "INVALID_GIT_REQUEST", "Invalid Git maintenance request.")
		return
	}
	ctx, cancel := context.WithTimeout(req.Context(), 30*time.Minute)
	defer cancel()
	write := req.Method == http.MethodPost
	busy := func() { controlError(w, 503, "UNAVAILABLE", "Git hosting is busy or unavailable.") }
	if !write {
		stop, ok := s.watchRead(cancel, requestConn(req))
		if !ok {
			busy()
			return
		}
		defer stop()
	}
	if !s.enter(repo, write) {
		busy()
		return
	}
	defer s.leave(repo, write)
	if !write {
		release, ok := s.stableRead(repo)
		if !ok {
			busy()
			return
		}
		defer release()
	}
	r, err := s.store.ByID(ctx, ws, repo)
	if app, ok := apperr.As(err); ok && app.Kind == apperr.KindNotFound || err == nil && r.DeletedAt != nil {
		controlError(w, 404, "REPOSITORY_NOT_FOUND", "Repository not found.")
		return
	}
	if err != nil {
		busy()
		return
	}
	if write && r.RestoreOperationID != "" {
		writeControlError(w, delivery.RepositoryRestoring())
		return
	}
	if write && r.ArchivedAt != nil {
		controlError(w, 409, "REPOSITORY_ARCHIVED", "Repository is archived.")
		return
	}
	if r.State != "ready" {
		controlError(w, 409, "REPOSITORY_NOT_READY", "Repository is not available for this operation.")
		return
	}
	rc := http.NewResponseController(w)
	if write {
		_ = rc.SetReadDeadline(time.Now().Add(5 * time.Second))
	}
	var result any
	switch path.Base(req.URL.Path) {
	case "sync":
		in := decodeWrite[gitlocal.MirrorRequest](w, req, 1<<20)
		if in == nil {
			return
		}
		defer clear(in.PrivateKey)
		// The body deadline must not interrupt a long fetch after authentication.
		_ = rc.SetReadDeadline(time.Time{})
		result, err = s.syncMirror(ctx, r, *in)
	case "status":
		result, err = s.lfsStatus(ctx, r)
	case "gc":
		in := decodeWrite[gitlocal.LFSGCRequest](w, req, 4096)
		if in == nil {
			return
		}
		if in.GraceHours == nil || *in.GraceHours < 1 || *in.GraceHours > 8760 || len(req.Header.Values(gitlocal.ActorHeader)) != 1 {
			controlError(w, 400, "INVALID_GIT_REQUEST", "Specify an administrator and a valid grace period.")
			return
		}
		_ = rc.SetReadDeadline(time.Time{})
		if err = s.checkAdmin(ctx, r, req.Header.Get(gitlocal.ActorHeader)); err == nil {
			var keep map[string]bool
			keep, err = s.disk.ReviewLFSOIDs(ctx, r)
			if err == nil {
				result, err = s.disk.GCLFSObjects(ctx, r, time.Duration(*in.GraceHours)*time.Hour, keep)
			}
		}
	}
	if err != nil {
		if app, ok := apperr.As(err); ok && (app.Kind == apperr.KindForbidden || app.Kind == apperr.KindConflict) {
			writeControlError(w, err)
		} else {
			busy()
		}
		return
	}
	_ = rc.SetWriteDeadline(time.Now().Add(15 * time.Second))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (s *Server) checkAdmin(ctx context.Context, r delivery.Repository, actor string, actions ...delivery.RepositoryAction) error {
	denied := apperr.Forbidden("FORBIDDEN", "Repository administration required.")
	if _, err := id.ParseUser(actor); err != nil {
		return denied
	}
	// The caller may have lost membership or an independent admin grant while queued.
	active, err := s.store.IsGitPrincipal(ctx, r.WorkspaceID, actor)
	if err != nil {
		return err
	}
	perms, err := delivery.RepositoryPermissions(ctx, s.store, r, actor)
	if err != nil {
		return err
	}
	for _, action := range actions {
		if !perms[action] {
			return denied
		}
	}
	if !active || !perms[delivery.ActionRead] || !perms[delivery.ActionAdmin] {
		return denied
	}
	return nil
}

func (s *Server) syncMirror(ctx context.Context, r delivery.Repository, in gitlocal.MirrorRequest) (delivery.MirrorSyncResult, error) {
	var result delivery.MirrorSyncResult
	if _, err := id.ParseOperation(in.OperationID); err != nil || !id.ValidGitMirror(in.MirrorID) {
		return result, delivery.MirrorChanged()
	}
	task := delivery.MirrorTask{WorkspaceID: r.WorkspaceID, MirrorID: in.MirrorID, OperationID: in.OperationID}
	m, err := s.store.ActiveMirror(ctx, task)
	if err != nil {
		return result, err
	}
	if m.ID != task.MirrorID || m.WorkspaceID != r.WorkspaceID || m.RepositoryID != r.ID || m.ActiveOperationID != task.OperationID || !m.Enabled || m.Status != "syncing" ||
		m.RequiresSecret != (m.Remote.SecretID != "") || m.RequiresSecret != (in.Token != "" || len(in.PrivateKey) > 0) {
		return result, delivery.MirrorChanged()
	}
	action, err := r.MirrorAction(m.Direction)
	if err != nil {
		return result, err
	}
	if err = s.checkAdmin(ctx, r, m.OperationActor, action); err != nil {
		return result, err
	}
	if err = s.reconcilePush(ctx, r); err != nil {
		return result, err
	}
	loc, err := delivery.ParseRemoteLocator(m.Remote.URL)
	if err != nil {
		return result, err
	}
	auth := delivery.RemoteAuth{Token: in.Token, SSHPrivateKey: in.PrivateKey, Username: m.Remote.AuthUsername, KnownHostLine: m.Remote.SSHKnownHost, HostKeyFingerprint: m.Remote.SSHHostFingerprint}
	if auth.Token != "" && auth.Username == "" {
		auth.Username = "git"
	}
	guard := gitexec.MirrorGuard{Actor: m.OperationActor, Approvals: m.ApprovedForceActions, Recheck: func(ctx context.Context) ([]delivery.ProtectionRule, error) {
		// The operation may have been disabled, or the actor revoked, during transfer.
		current, e := s.store.ActiveMirror(ctx, task)
		if e != nil {
			return nil, e
		}
		if current.ID != m.ID || current.OperationActor != m.OperationActor || current.RepositoryID != r.ID ||
			current.Direction != m.Direction || current.ActiveOperationID != task.OperationID || !current.Enabled ||
			current.Status != "syncing" || !current.UpdatedAt.Equal(m.UpdatedAt) {
			return nil, delivery.MirrorChanged()
		}
		repo, e := s.store.ByID(ctx, r.WorkspaceID, r.ID)
		if e != nil {
			return nil, e
		}
		if repo.RestoreOperationID != "" {
			return nil, delivery.RepositoryRestoring()
		}
		if repo.DeletedAt != nil || repo.ArchivedAt != nil || repo.State != "ready" || repo.DefaultBranch != r.DefaultBranch {
			return nil, delivery.MirrorChanged()
		}
		currentAction, e := repo.MirrorAction(current.Direction)
		if e != nil {
			return nil, e
		}
		if e = s.checkAdmin(ctx, repo, m.OperationActor, currentAction); e != nil {
			return nil, e
		}
		if m.Direction == delivery.MirrorPull {
			return s.store.ProtectionRules(ctx, repo)
		}
		return nil, nil
	}}
	switch {
	case m.Direction == delivery.MirrorPull:
		result, err = s.disk.SyncPullMirror(ctx, r, task.OperationID, loc, m.MirrorScope, m.LastBaseline, auth, s.policy, guard)
	case m.Direction == delivery.MirrorPush && m.ConfirmExternalPublish:
		result, err = s.disk.SyncPushMirror(ctx, r, task.OperationID, loc, m.MirrorScope, m.LastBaseline, auth, s.policy, guard)
	default:
		return result, delivery.MirrorChanged()
	}
	// A remote can reject a subset after accepting other refs. Keep the reconciled evidence.
	if err != nil && !result.Partial {
		return result, apperr.Conflict("GIT_MIRROR_SYNC_FAILED", "Mirror synchronization failed.")
	}
	return result, nil
}

func (s *Server) lfsStatus(ctx context.Context, r delivery.Repository) (delivery.LFSStatus, error) {
	report := delivery.LFSStatus{LFSEnabled: s.lfsBaseURL != ""}
	missing, err := s.disk.MissingLFSObjects(ctx, r)
	if err != nil {
		return report, err
	}
	report.MissingObjects = missing
	if s.storageRoot == nil {
		return report, errors.New("missing Git root")
	}
	// Walk only canonical shard paths. Temporary uploads and links are never counted.
	base := "lfs/" + r.ID
	for _, dir := range []string{"lfs", base} {
		info, err := s.storageRoot.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return report, nil
		}
		if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			return report, errors.New("invalid LFS store")
		}
	}
	err = fs.WalkDir(s.storageRoot.FS(), base, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if name == base {
			return nil
		}
		rel := strings.TrimPrefix(name, base+"/")
		oid := entry.Name()
		if entry.IsDir() {
			if len(oid) != 2 || strings.Count(rel, "/") > 1 {
				return fs.SkipDir
			}
			info, err := entry.Info()
			if err != nil || info.Mode().Perm()&0077 != 0 {
				return errors.New("invalid LFS directory")
			}
			return nil
		}
		if !entry.Type().IsRegular() || !delivery.ValidLFSOID(oid) || rel != oid[:2]+"/"+oid[2:4]+"/"+oid {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return errors.New("invalid LFS object")
		}
		report.ObjectCount++
		report.TotalBytes += info.Size()
		return nil
	})
	return report, err
}
