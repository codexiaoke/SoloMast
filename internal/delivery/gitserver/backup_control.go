package gitserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"slices"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func validRestoreLineage(source, target delivery.Repository) bool {
	if !source.ForkPrivateUpstream {
		return !target.ForkPrivateUpstream && target.ForkParentWorkspaceID == nil && target.ForkParentRepositoryID == nil
	}
	return target.ForkPrivateUpstream && source.ForkParentWorkspaceID != nil && source.ForkParentRepositoryID != nil &&
		target.ForkOf(delivery.Repository{WorkspaceID: *source.ForkParentWorkspaceID, ID: *source.ForkParentRepositoryID})
}

type restoreReservations interface {
	IsRestoreTarget(context.Context, delivery.Repository) (bool, error)
}

func (s *Server) registerBackupControl(mux *http.ServeMux) {
	const base = "/v1/repos/{workspace}/{repo}/"
	mux.HandleFunc("GET /v1/diagnostics", s.diagnostics)
	mux.HandleFunc("GET "+base+"export", s.backupControl)
	mux.HandleFunc("POST "+base+"backups", s.backupControl)
	for _, op := range []string{"verify", "restore-preview", "restore"} {
		mux.HandleFunc("POST "+base+"backups/{backupId}/"+op, s.backupControl)
	}
}

func (s *Server) diagnostics(w http.ResponseWriter, req *http.Request) {
	ctx, cancel := context.WithTimeout(req.Context(), 10*time.Second)
	defer cancel()
	report, err := s.disk.HostDiagnostics(ctx)
	if err == nil {
		report.PendingPushes, err = s.store.CountPendingPushes(ctx)
	}
	if err != nil {
		browseError(w, err)
		return
	}
	st := s.snapshot()
	report.State, report.ActiveTransfers = st.State, st.ActiveTransfers
	report.HTTPEnabled, report.SSHEnabled, report.LFSEnabled = st.HTTPEnabled, st.SSHEnabled, st.LFSEnabled
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(report)
}

func (s *Server) backupControl(w http.ResponseWriter, req *http.Request) {
	ws, repo, key := req.PathValue("workspace"), req.PathValue("repo"), req.PathValue("backupId")
	op, actor := path.Base(req.URL.Path), req.Header.Get(gitlocal.ActorHeader)
	if _, err := id.ParseWorkspace(ws); err != nil || !id.ValidRepository(repo) || req.URL.RawQuery != "" ||
		key != "" && !id.ValidGitBackup(key) || len(req.Header.Values(gitlocal.ActorHeader)) != 1 {
		browseError(w, gitexec.ErrInvalidQuery)
		return
	}
	ctx, cancel := context.WithTimeout(req.Context(), 30*time.Minute)
	defer cancel()
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(10 * time.Second))
	var plan delivery.RestorePlan
	var data json.RawMessage
	var selection delivery.ExportSelection
	repos := []string{repo}
	switch op {
	case "backups":
		in := decodeWrite[gitlocal.BackupRequest](w, req, 32<<20)
		if in == nil {
			return
		}
		if !id.ValidGitBackup(in.BackupID) {
			browseError(w, gitexec.ErrInvalidQuery)
			return
		}
		key, data = in.BackupID, in.Metadata
	case "export":
		in := decodeWrite[delivery.ExportSelection](w, req, 64<<20)
		if in == nil {
			return
		}
		selection = *in
		data = selection.Metadata
	default:
		in := decodeWrite[delivery.RestorePlan](w, req, 4096)
		if in == nil {
			return
		}
		plan = *in
		if op != "verify" && (!id.ValidRepository(plan.TargetID) || !delivery.ValidName(plan.TargetName) || plan.Overwrite != (plan.TargetID == repo)) {
			browseError(w, gitexec.ErrInvalidQuery)
			return
		}
		if op == "restore" {
			if _, err := id.ParseOperation(plan.OperationID); err != nil || plan.Overwrite != plan.ConfirmOverwrite {
				browseError(w, gitexec.ErrInvalidQuery)
				return
			}
			if !plan.Overwrite {
				repos = append(repos, plan.TargetID)
			}
		}
	}
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Now().Add(30 * time.Minute))
	busy := func() {
		if op == "restore" && plan.Overwrite && !plan.Reconcile {
			controlError(w, 503, "RESTORE_BUSY", "Git hosting is busy or draining.")
			return
		}
		controlError(w, 503, "UNAVAILABLE", "Git hosting is busy or draining.")
	}
	write := op == "backups" || op == "restore"
	if !write {
		stop, ok := s.watchRead(cancel, requestConn(req))
		if !ok {
			busy()
			return
		}
		defer stop()
	}
	if !s.enterRepos(repos, write) {
		busy()
		return
	}
	defer s.leaveRepos(repos, write)
	if !write {
		release, ok := s.stableRead(repo)
		if !ok {
			busy()
			return
		}
		defer release()
	} else if op == "restore" && plan.Overwrite {
		// A clone must not see a directory exchange between ref discovery and object reads.
		s.mu.Lock()
		ready := s.readers[repo] == 0
		if ready {
			s.restoring[repo] = true
		}
		s.mu.Unlock()
		if !ready {
			busy()
			return
		}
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
	if r.State != "ready" {
		controlError(w, 409, "REPOSITORY_NOT_READY", "Repository is not ready.")
		return
	}
	if err = s.checkAdmin(ctx, r, actor); err != nil {
		writeControlError(w, err)
		return
	}
	if r.RestoreOperationID != "" && op != "verify" && (op != "restore" || !plan.Overwrite || r.RestoreOperationID != plan.OperationID) {
		writeControlError(w, delivery.RepositoryRestoring())
		return
	}
	var result any
	switch op {
	case "backups", "export":
		if op == "backups" {
			if err = s.reconcilePush(ctx, r); err != nil {
				writeControlError(w, err)
				return
			}
		}
		// Compare after acquiring the stable lease. A changed projection would join
		// Git refs to collaboration records from a different point in time.
		snapshot, e := s.store.BackupMetadata(ctx, r)
		if e != nil {
			busy()
			return
		}
		if op == "export" {
			// Never accept an expanded file list or a stale release grant from the panel.
			perms, e := delivery.RepositoryPermissions(ctx, s.store, r, actor)
			if e != nil {
				busy()
				return
			}
			allowed, e := delivery.SelectExport(snapshot, perms[delivery.ActionRelease])
			if e != nil {
				busy()
				return
			}
			if !slices.Equal(selection.Attachments, allowed.Attachments) {
				controlError(w, 409, "REPOSITORY_CHANGED", "Attachment inventory changed.")
				return
			}
			selection = allowed
			snapshot = allowed.Metadata
		}
		if len(data) > 0 {
			expected, e := json.Marshal(snapshot)
			actual, decodeErr := json.Marshal(data)
			if e != nil || decodeErr != nil || !bytes.Equal(expected, actual) {
				controlError(w, 409, "REPOSITORY_CHANGED", "Collaboration data changed.")
				return
			}
		}
		if op == "export" {
			w.Header().Set("Content-Type", "application/gzip")
			stream := &archiveWriter{w: w}
			if err = s.disk.ExportRepository(ctx, r, selection, stream); err != nil {
				if stream.started {
					panic(http.ErrAbortHandler)
				}
				browseError(w, err)
			}
			return
		}
		var receipt delivery.BackupResult
		receipt.Manifest, receipt.Verification, err = s.disk.CreateBackup(ctx, r, key, snapshot)
		result = receipt
	default:
		result, err = s.useBackup(ctx, r, op, actor, key, plan)
	}
	if err != nil {
		if app, ok := apperr.As(err); ok && app.Kind == apperr.KindNotFound {
			controlError(w, 404, "GIT_BACKUP_NOT_FOUND", "Backup not found.")
			return
		}
		writeControlError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (s *Server) useBackup(ctx context.Context, r delivery.Repository, op, actor, key string, plan delivery.RestorePlan) (any, error) {
	m, err := s.disk.BackupInventory(key)
	if _, unavailable := apperr.As(err); unavailable {
		return nil, err
	}
	if err == nil && (m.WorkspaceID != r.WorkspaceID || m.RepositoryID != r.ID) {
		return nil, delivery.BackupMissing()
	}
	archiveID := m.BackupID
	m.BackupID = key
	invalid := apperr.Conflict("GIT_BACKUP_NOT_READY", "Cannot verify the recovery point.")
	if err != nil || plan.ManifestDigest == "" || delivery.ManifestDigest(m) != plan.ManifestDigest {
		if op == "verify" {
			return delivery.BackupVerification{BackupID: key, Errors: []string{"Backup inventory check failed."}}, nil
		}
		return nil, invalid
	}
	if op == "verify" {
		v, e := s.disk.VerifyBackup(ctx, archiveID)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		v.BackupID = key
		if e != nil {
			v.Errors = []string{"Backup integrity check or restore drill failed."}
		}
		return v, nil
	}
	if plan.Reconcile {
		if op != "restore" || !plan.Overwrite || r.RestoreOperationID != plan.OperationID {
			return nil, delivery.RepositoryRestoring()
		}
		if err = s.checkOverwriteAccess(ctx, r, actor); err != nil {
			return nil, err
		}
		m.BackupID = archiveID
		if err = s.disk.ReconcileRestore(ctx, plan.OperationID, r, m); err != nil {
			return nil, delivery.RepositoryRestoring()
		}
		return s.safetyReceipt(ctx, r, plan.OperationID)
	}
	if !plan.SourceUpdatedAt.Equal(r.UpdatedAt) || plan.PolicyVersion != r.PolicyVersion {
		if plan.Overwrite {
			return nil, stalePreview()
		}
		return nil, apperr.Conflict("REPOSITORY_CHANGED", "Repository changed.")
	}
	target := r
	if plan.Overwrite {
		if r.ArchivedAt != nil {
			return nil, apperr.Conflict("REPOSITORY_ARCHIVED", "Repository is archived.")
		}
		if plan.TargetName != r.Name {
			return nil, apperr.Conflict("REPOSITORY_CHANGED", "Repository name changed.")
		}
		if err = s.checkOverwriteAccess(ctx, r, actor); err != nil {
			return nil, err
		}
		if op == "restore" {
			if r.RestoreOperationID != plan.OperationID {
				return nil, delivery.RepositoryRestoring()
			}
			if err = s.reconcilePush(ctx, r); err != nil {
				return nil, err
			}
		}
	} else {
		target = delivery.Repository{ID: plan.TargetID, WorkspaceID: r.WorkspaceID, OwnerID: actor, Name: plan.TargetName, DefaultBranch: m.DefaultBranch}
		if op == "restore" {
			target, err = s.store.ByID(ctx, r.WorkspaceID, plan.TargetID)
			if err != nil {
				return nil, err
			}
			reservations, ok := s.store.(restoreReservations)
			if !ok || target.State != "provisioning" || target.Visibility != "private" || target.OwnerID != actor || target.Name != plan.TargetName ||
				target.DefaultBranch != m.DefaultBranch || target.DeletedAt != nil || target.ArchivedAt != nil || !validRestoreLineage(r, target) {
				return nil, gitexec.ErrInvalidQuery
			}
			reserved, e := reservations.IsRestoreTarget(ctx, target)
			if e != nil {
				return nil, e
			}
			if !reserved {
				return nil, gitexec.ErrInvalidQuery
			}
		}
	}
	preview, err := s.disk.PreviewRestore(ctx, archiveID, target, plan.Overwrite)
	if err != nil {
		return nil, invalid
	}
	preview.BackupID = key
	token, metadata, items, err := s.previewState(ctx, r, actor, preview, plan.ManifestDigest)
	if err != nil {
		return nil, err
	}
	preview.PreviewToken = token
	if op == "restore-preview" {
		return preview, nil
	}
	if plan.Overwrite {
		if token != plan.PreviewToken {
			return nil, stalePreview()
		}
		if err = m.CheckAttachments(items); err != nil {
			return nil, err
		}
	}
	if preview.ObjectFormatMismatch {
		return nil, apperr.Conflict("GIT_OBJECT_FORMAT_MISMATCH", "Git object formats differ.")
	}
	// The drill can take minutes. Recheck the repository and actor before publication.
	current, err := s.store.ByID(ctx, r.WorkspaceID, r.ID)
	if err != nil {
		return nil, err
	}
	if current.DeletedAt != nil || !current.UpdatedAt.Equal(r.UpdatedAt) || current.PolicyVersion != r.PolicyVersion {
		if plan.Overwrite {
			return nil, stalePreview()
		}
		return nil, apperr.Conflict("REPOSITORY_CHANGED", "Repository changed.")
	}
	if err = s.checkAdmin(ctx, current, actor); err != nil {
		return nil, err
	}
	m.BackupID = archiveID
	guard := gitexec.RestoreGuard{ManifestDigest: delivery.ManifestDigest(m), Metadata: metadata, BeforeSwap: func(ctx context.Context) error {
		// Staging includes a second full drill. The fence must still be ours when it finishes.
		current, e := s.store.ByID(ctx, r.WorkspaceID, r.ID)
		if e != nil {
			return e
		}
		if current.RestoreOperationID != plan.OperationID || !current.UpdatedAt.Equal(r.UpdatedAt) {
			return delivery.RepositoryRestoring()
		}
		if e = s.checkOverwriteAccess(ctx, current, actor); e != nil {
			return e
		}
		latest, _, _, e := s.previewState(ctx, current, actor, preview, plan.ManifestDigest)
		if e != nil {
			return e
		}
		if latest != token {
			return stalePreview()
		}
		return nil
	}}
	if err = s.disk.RestoreBackup(ctx, archiveID, plan.OperationID, target, plan.Overwrite, guard); err != nil {
		if errors.Is(err, gitexec.ErrRestoreUncertain) {
			return nil, apperr.Conflict("RESTORE_RECONCILIATION_REQUIRED", "Check the restore journal.")
		}
		if _, ok := apperr.As(err); ok {
			return nil, err
		}
		return nil, apperr.Conflict("RESTORE_NOT_APPLIED", "Restore was not applied.")
	}
	if !plan.Overwrite {
		return delivery.BackupResult{}, nil
	}
	return s.safetyReceipt(ctx, r, plan.OperationID)
}

func stalePreview() error {
	return apperr.Conflict("RESTORE_PREVIEW_STALE", "Preview the current repository again.")
}

func (s *Server) checkOverwriteAccess(ctx context.Context, r delivery.Repository, actor string) error {
	if r.State != "ready" || r.ArchivedAt != nil || r.DeletedAt != nil {
		return delivery.RepositoryRestoring()
	}
	locked, err := s.store.HasPullMirror(ctx, r)
	if err != nil {
		return err
	}
	if locked {
		return delivery.PullMirrorReadOnly()
	}
	if r.Visibility == "public" {
		return s.checkAdmin(ctx, r, actor, delivery.ActionPublish)
	}
	return s.checkAdmin(ctx, r, actor)
}

func (s *Server) previewState(ctx context.Context, r delivery.Repository, actor string, preview delivery.RestorePreview, digest string) (string, json.RawMessage, []delivery.AttachmentExportItem, error) {
	if !preview.Overwrite {
		return "", nil, nil, nil
	}
	refs, err := s.disk.Refs(ctx, r)
	if err != nil {
		return "", nil, nil, err
	}
	data, err := s.store.BackupMetadata(ctx, r)
	if err != nil {
		return "", nil, nil, err
	}
	snapshot, err := delivery.SelectExport(data, true)
	if err != nil {
		return "", nil, nil, err
	}
	raw, err := json.Marshal([]any{actor, r.WorkspaceID, r.ID, r.Name, r.Visibility, preview.BackupID, digest, r.DefaultBranch,
		preview.Overwrite, preview.TargetRepositoryID, preview.AddedRefs, preview.UpdatedRefs, preview.RemovedRefs,
		preview.ObjectFormatMismatch, refs, snapshot.Attachments, r.PolicyVersion})
	if err != nil {
		return "", nil, nil, err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), data, snapshot.Attachments, nil
}

func (s *Server) safetyReceipt(ctx context.Context, r delivery.Repository, operation string) (delivery.BackupResult, error) {
	// Recover the automatic snapshot even if the caller disconnects after the exchange.
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Minute)
	defer cancel()
	uncertain := apperr.Conflict("RESTORE_RECONCILIATION_REQUIRED", "Check the restore journal.")
	safetyID := delivery.PreRestoreID(operation)
	before, err := s.disk.BackupInventory(safetyID)
	if err != nil || before.RepositoryID != r.ID || before.WorkspaceID != r.WorkspaceID || before.BackupID != "pre-restore-"+operation {
		return delivery.BackupResult{}, uncertain
	}
	v, err := s.disk.VerifyBackup(finish, before.BackupID)
	if err != nil || !v.Valid {
		return delivery.BackupResult{}, uncertain
	}
	before.BackupID, v.BackupID = safetyID, safetyID
	return delivery.BackupResult{Manifest: before, Verification: v}, nil
}
