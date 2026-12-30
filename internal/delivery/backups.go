package delivery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// HostDiagnostics exposes health indicators without local paths or configuration secrets.
type HostDiagnostics struct {
	State                 string    `json:"state"`
	GitVersion            string    `json:"gitVersion"`
	HTTPEnabled           bool      `json:"httpEnabled"`
	SSHEnabled            bool      `json:"sshEnabled"`
	LFSEnabled            bool      `json:"lfsEnabled"`
	ActiveTransfers       int       `json:"activeTransfers"`
	PendingPushes         int64     `json:"pendingPushes"`
	StorageTotalBytes     int64     `json:"storageTotalBytes"`
	StorageAvailableBytes int64     `json:"storageAvailableBytes"`
	HooksHealthy          bool      `json:"hooksHealthy"`
	CheckedAt             time.Time `json:"checkedAt"`
}

// RepositoryBackup binds the recovery point and its latest drill to one repository.
type RepositoryBackup struct {
	ID, WorkspaceID, RepositoryID string
	TriggerKind, Status           string
	OperationID, CreatedBy        string
	RestoreSourceID               string
	Manifest                      *BackupManifest
	Verification                  *BackupVerification
	SizeBytes                     int64
	ErrorCode, ErrorMessage       string
	VerifiedAt, FinishedAt        *time.Time
	CreatedAt                     time.Time
}

// BackupResult is returned only after a successful disk publication and drill.
type BackupResult struct {
	Manifest     BackupManifest     `json:"manifest"`
	Verification BackupVerification `json:"verification"`
}

// BackupSchedule keeps the durable timer separate from the last successful recovery point.
type BackupSchedule struct {
	WorkspaceID, RepositoryID  string
	Enabled                    bool
	IntervalHours, RetainCount int32
	ScheduledOperationID       string
	LastBackupAt, NextBackupAt *time.Time
	UpdatedBy                  string
	UpdatedAt                  time.Time
}

// BackupTask fences obsolete timers without carrying repository data into River.
type BackupTask struct {
	WorkspaceID  string `json:"workspaceId"`
	RepositoryID string `json:"repositoryId"`
	OperationID  string `json:"operationId"`
}

// RestoreOptions requires positive confirmation before replacing live history.
type RestoreOptions struct {
	Overwrite, ConfirmOverwrite bool
	TargetName, ConfirmName     string
	PreviewToken, OperationID   string
}

// RestorePlan binds the target reservation and operation to the checked source.
type RestorePlan struct {
	PreviewToken     string    `json:"previewToken,omitempty"`
	Reconcile        bool      `json:"reconcile,omitempty"`
	TargetID         string    `json:"targetId"`
	TargetName       string    `json:"targetName"`
	Overwrite        bool      `json:"overwrite"`
	OperationID      string    `json:"operationId,omitempty"`
	ConfirmOverwrite bool      `json:"confirmOverwrite,omitempty"`
	ManifestDigest   string    `json:"manifestDigest"`
	SourceUpdatedAt  time.Time `json:"sourceUpdatedAt"`
	PolicyVersion    int64     `json:"policyVersion"`
}

// ManifestDigest pins the database inventory even if a damaged archive has a new sidecar.
func ManifestDigest(m BackupManifest) string {
	data, err := json.Marshal(m)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// PreRestoreID preserves the operation UUID so offline tools can find the kernel snapshot.
func PreRestoreID(operation string) string {
	return "bkp_" + strings.TrimPrefix(operation, "opr_")
}

// BackupHosting is restricted to the requesting administrator and registered recovery point.
type BackupHosting interface {
	CreateBackup(context.Context, Repository, string, string, json.RawMessage) (BackupResult, error)
	VerifyBackup(context.Context, Repository, string, string, string) (BackupVerification, error)
	PreviewRestore(context.Context, Repository, string, string, RestorePlan) (RestorePreview, error)
	RestoreBackup(context.Context, Repository, string, string, RestorePlan) (BackupResult, error)
	ExportRepository(context.Context, Repository, string, ExportSelection, io.Writer) error
}

// BackupStore keeps Git I/O outside transactional authorization and durable publication.
type BackupStore interface {
	BackupMetadata(context.Context, Repository) (json.RawMessage, error)
	StartBackup(context.Context, Repository, RepositoryBackup) (RepositoryBackup, error)
	FinishBackup(context.Context, Repository, RepositoryBackup) (RepositoryBackup, error)
	RecordVerification(context.Context, Repository, string, BackupVerification) error
	GetBackup(context.Context, Repository, string) (RepositoryBackup, error)
	GetRestoreSource(context.Context, Repository, string, string) (RepositoryBackup, error)
	ListBackups(context.Context, Repository, int32, int32) ([]RepositoryBackup, error)
	DisableBackupTimer(context.Context, BackupTask) error
	GetBackupSchedule(context.Context, Repository) (BackupSchedule, error)
	PutBackupSchedule(context.Context, Repository, BackupSchedule) (BackupSchedule, error)
	CheckRestoreName(context.Context, Repository, string) error
	ReserveRestore(context.Context, Repository, Repository, string) error
	ReleaseRestore(context.Context, Repository) error
	PublishRestore(context.Context, Repository, Repository, string, string, string, *RepositoryBackup) (Repository, error)
}

func (s *Service) backupAdmin(ctx context.Context, a Scope, repo string) (Repository, error) {
	r, err := s.authorizeRepo(ctx, a, repo, ActionAdmin)
	if err == nil {
		err = r.ready()
	}
	return r, err
}

// ListBackups filters before pagination and excludes expired scheduled copies.
func (s *Service) ListBackups(ctx context.Context, a Scope, repo string, limit, offset int) ([]RepositoryBackup, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 1000000 {
		return nil, apperr.InvalidArgument("INVALID_PAGE", "Invalid backup pagination.")
	}
	r, err := s.backupAdmin(ctx, a, repo)
	if err != nil {
		return nil, err
	}
	return s.store.ListBackups(ctx, r, int32(limit), int32(offset))
}

// BackupMissing conceals recovery points owned by other repositories.
func BackupMissing() error { return apperr.NotFound("GIT_BACKUP_NOT_FOUND", "Backup not found.") }

func (s *Service) backup(ctx context.Context, a Scope, repo, key string) (Repository, RepositoryBackup, error) {
	r, err := s.backupAdmin(ctx, a, repo)
	if err != nil {
		return r, RepositoryBackup{}, err
	}
	if !id.ValidGitBackup(key) {
		return r, RepositoryBackup{}, BackupMissing()
	}
	b, err := s.store.GetBackup(ctx, r, key)
	return r, b, err
}

// GetBackup reads the last durable report without requiring an online host.
func (s *Service) GetBackup(ctx context.Context, a Scope, repo, key string) (RepositoryBackup, error) {
	_, b, err := s.backup(ctx, a, repo, key)
	return b, err
}

func point(r Repository, actor, trigger, op string) RepositoryBackup {
	var key string
	if trigger == "pre_restore" {
		key = PreRestoreID(op)
	} else {
		key = id.NewGitBackup()
	}
	return RepositoryBackup{ID: key, WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, CreatedBy: actor, TriggerKind: trigger, OperationID: op, Status: "running"}
}

func (b *RepositoryBackup) accept(result BackupResult) error {
	m, v := result.Manifest, result.Verification
	if m.BackupID != b.ID || m.WorkspaceID != b.WorkspaceID || m.RepositoryID != b.RepositoryID || v.BackupID != b.ID || !v.Valid || !v.FsckPassed || !v.ChecksumMatches || !ValidBranch(m.DefaultBranch) {
		return Offline(errors.New("invalid backup receipt"))
	}
	b.Status, b.Manifest, b.Verification = "ready", &m, &v
	b.SizeBytes = m.BundleSize
	for _, files := range [][]BackupFileChecksum{m.LFSObjects, m.Attachments} {
		for _, file := range files {
			b.SizeBytes += file.Size
		}
	}
	return nil
}

// CreateBackup captures a manual point synchronously so callers immediately receive the drill.
func (s *Service) CreateBackup(ctx context.Context, a Scope, repo string) (RepositoryBackup, error) {
	r, err := s.backupAdmin(ctx, a, repo)
	if err != nil {
		return RepositoryBackup{}, err
	}
	saved, err := s.capture(ctx, r, point(r, a.User.String(), "manual", id.NewOperation().String()))
	if err != nil {
		return RepositoryBackup{}, err
	}
	// Recording a system receipt does not authorize disclosing its inventory to the original caller.
	if _, err = s.backupAdmin(ctx, a, repo); err != nil {
		if app, ok := apperr.As(err); ok && (app.Kind == apperr.KindForbidden || app.Kind == apperr.KindNotFound) {
			return RepositoryBackup{}, apperr.Forbidden("FORBIDDEN", "Repository administration required.")
		}
		return RepositoryBackup{}, err
	}
	return saved, nil
}

func (s *Service) capture(ctx context.Context, r Repository, b RepositoryBackup) (RepositoryBackup, error) {
	b, err := s.store.StartBackup(ctx, r, b)
	if err != nil || b.ID == "" {
		return b, err
	}
	data, err := s.store.BackupMetadata(ctx, r)
	if err == nil {
		var result BackupResult
		result, err = s.host.CreateBackup(ctx, r, b.CreatedBy, b.ID, data)
		if err == nil {
			err = b.accept(result)
		} else {
			err = hostError(err)
		}
	}
	if err != nil {
		b.Status, b.ErrorCode, b.ErrorMessage = "failed", "GIT_BACKUP_FAILED", "Cannot create a verified recovery point."
	}
	// A disconnected caller must not discard the outcome of an accepted disk operation.
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	saved, saveErr := s.store.FinishBackup(finish, r, b)
	if saveErr != nil {
		return RepositoryBackup{}, saveErr
	}
	return saved, err
}

func unavailableBackup() error {
	return apperr.Conflict("GIT_BACKUP_NOT_READY", "A verified recovery point is required.")
}

// VerifyBackup records integrity failures separately from an unreachable host.
func (s *Service) VerifyBackup(ctx context.Context, a Scope, repo, key string) (BackupVerification, error) {
	r, b, err := s.backup(ctx, a, repo, key)
	if err != nil {
		return BackupVerification{}, err
	}
	if b.Manifest == nil || b.Status != "ready" && b.Status != "corrupted" {
		return BackupVerification{}, unavailableBackup()
	}
	v, err := s.host.VerifyBackup(ctx, r, a.User.String(), key, ManifestDigest(*b.Manifest))
	if err != nil {
		return BackupVerification{}, hostError(err)
	}
	if v.BackupID != key {
		return BackupVerification{}, Offline(errors.New("invalid verification receipt"))
	}
	return v, s.store.RecordVerification(ctx, r, a.User.String(), v)
}

func (s *Service) planRestore(ctx context.Context, a Scope, repo, key string, opts RestoreOptions, execute bool) (Repository, Repository, RestorePlan, error) {
	r, err := s.backupAdmin(ctx, a, repo)
	plan := RestorePlan{Overwrite: opts.Overwrite, ConfirmOverwrite: opts.ConfirmOverwrite, PreviewToken: opts.PreviewToken, OperationID: opts.OperationID, Reconcile: opts.OperationID != ""}
	target := r
	if err != nil {
		return r, target, plan, err
	}
	if !id.ValidGitBackup(key) {
		return r, target, plan, BackupMissing()
	}
	b, err := s.store.GetRestoreSource(ctx, r, key, plan.OperationID)
	if err != nil {
		return r, target, plan, err
	}
	if b.Status != "ready" || b.Manifest == nil || b.Verification == nil || !b.Verification.Valid {
		return r, target, plan, unavailableBackup()
	}
	invalid := apperr.InvalidArgument("INVALID_GIT_RESTORE", "Specify a new repository name or confirm overwrite with the current name.")
	if r.RestoreOperationID != "" && (!plan.Reconcile || r.RestoreOperationID != opts.OperationID) {
		return r, target, plan, RepositoryRestoring()
	}
	if plan.Reconcile {
		if _, e := id.ParseOperation(opts.OperationID); e != nil || !execute || !opts.Overwrite {
			return r, target, plan, invalid
		}
	}
	if opts.Overwrite {
		if !plan.Reconcile {
			err = r.writable()
		}
		if err != nil {
			return r, target, plan, err
		}
		if r.Visibility == "public" {
			if _, err = s.authorizeRepo(ctx, a, repo, ActionPublish); err != nil {
				return r, target, plan, err
			}
		}
		if opts.TargetName != "" || execute && (!opts.ConfirmOverwrite || opts.ConfirmName != r.Name || !ValidLFSOID(opts.PreviewToken)) {
			return r, target, plan, invalid
		}
	} else {
		if !ValidName(opts.TargetName) || opts.ConfirmOverwrite || opts.ConfirmName != "" || opts.PreviewToken != "" {
			return r, target, plan, invalid
		}
		// The target is always in the same workspace. Source grants cannot substitute for membership.
		if err = s.access.CanWriteWorkspace(ctx, a.User, a.Workspace); err != nil {
			return r, target, plan, err
		}
		if err = s.store.CheckRestoreName(ctx, r, opts.TargetName); err != nil {
			return r, target, plan, err
		}
		target = Repository{ID: id.NewRepository(), Name: opts.TargetName, WorkspaceID: r.WorkspaceID, OwnerID: a.User.String(), Visibility: "private", State: "provisioning"}
		if r.ForkPrivateUpstream {
			target.ForkParentWorkspaceID, target.ForkParentRepositoryID = r.ForkParentWorkspaceID, r.ForkParentRepositoryID
			target.ForkPrivateUpstream = true
		}
	}
	target.DefaultBranch = b.Manifest.DefaultBranch
	plan.SourceUpdatedAt, plan.PolicyVersion = r.UpdatedAt, r.PolicyVersion
	plan.TargetName, plan.TargetID, plan.ManifestDigest = target.Name, target.ID, ManifestDigest(*b.Manifest)
	return r, target, plan, nil
}

// PreviewRestore performs a full drill without reserving a name or replacing any refs.
func (s *Service) PreviewRestore(ctx context.Context, a Scope, repo, key string, opts RestoreOptions) (RestorePreview, error) {
	r, _, plan, err := s.planRestore(ctx, a, repo, key, opts, false)
	if err != nil {
		return RestorePreview{}, err
	}
	p, err := s.host.PreviewRestore(ctx, r, a.User.String(), key, plan)
	return p, hostError(err)
}

// RestoreBackup publishes only a fresh private registration or the explicitly confirmed original.
func (s *Service) RestoreBackup(ctx context.Context, a Scope, repo, key string, opts RestoreOptions) (Repository, error) {
	r, target, plan, err := s.planRestore(ctx, a, repo, key, opts, true)
	if err != nil {
		return Repository{}, err
	}
	actor := a.User.String()
	if !plan.Reconcile {
		plan.OperationID = id.NewOperation().String()
	}
	var safety *RepositoryBackup
	if plan.Overwrite {
		before := point(r, actor, "pre_restore", plan.OperationID)
		before.RestoreSourceID = key
		if plan.Reconcile {
			before, err = s.store.GetBackup(ctx, r, before.ID)
			if err != nil {
				return Repository{}, err
			}
			if before.OperationID != plan.OperationID || before.TriggerKind != "pre_restore" || before.RestoreSourceID != key {
				return Repository{}, BackupMissing()
			}
			if before.Status == "ready" {
				return r, nil
			}
			if before.Status != "running" || r.RestoreOperationID != plan.OperationID {
				return Repository{}, unavailableBackup()
			}
		} else {
			before, err = s.store.StartBackup(ctx, r, before)
			if err != nil {
				return Repository{}, err
			}
		}
		safety = &before
	} else if err = s.store.ReserveRestore(ctx, r, target, actor); err != nil {
		return Repository{}, err
	}
	// Once the reservation is durable, losing the browser must not lose the
	// host receipt after a successful directory exchange.
	restore, stop := context.WithTimeout(context.WithoutCancel(ctx), 31*time.Minute)
	defer stop()
	result, err := s.host.RestoreBackup(restore, r, actor, key, plan)
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if err != nil {
		if safety != nil {
			// Only a definite rejection before the swap can release the durable fence.
			if plan.Reconcile || !rejectedRestore(err) {
				return Repository{}, restorePending(plan.OperationID)
			}
			safety.Status, safety.ErrorCode, safety.ErrorMessage = "failed", "GIT_RESTORE_FAILED", "Check the host for a pre-restore recovery point."
			if _, e := s.store.FinishBackup(finish, r, *safety); e != nil {
				return Repository{}, e
			}
		} else if e := s.store.ReleaseRestore(finish, target); e != nil {
			return Repository{}, e
		}
		return Repository{}, hostError(err)
	}
	if safety != nil {
		if err = safety.accept(result); err != nil {
			return Repository{}, restorePending(plan.OperationID)
		}
	}
	saved, err := s.store.PublishRestore(finish, r, target, actor, key, plan.OperationID, safety)
	if err != nil && safety != nil {
		return Repository{}, restorePending(plan.OperationID)
	}
	return saved, err
}

func rejectedRestore(err error) bool {
	failure, ok := errors.AsType[controlError](err)
	if !ok {
		return false
	}
	status, code := failure.ControlStatus()
	// The private host emits RESTORE_BUSY only before admitting an overwrite.
	if code == "RESTORE_BUSY" {
		return status == 503
	}
	if status < 400 || status >= 500 {
		return false
	}
	switch code {
	case "REPOSITORY_NOT_FOUND", "REPOSITORY_NOT_READY", "REPOSITORY_CHANGED", "REPOSITORY_ARCHIVED",
		"POLICY_CHANGED", "GIT_BACKUP_NOT_FOUND", "GIT_BACKUP_NOT_READY", "GIT_OBJECT_FORMAT_MISMATCH",
		"RESTORE_PREVIEW_STALE", "RESTORE_ATTACHMENT_CONFLICT", "PULL_MIRROR_READ_ONLY",
		"REPOSITORY_PULL_MIRROR_READONLY", "FORBIDDEN", "INVALID_GIT_REQUEST":
		return true
	}
	return false
}

func restorePending(op string) error {
	e := apperr.Conflict("RESTORE_RECONCILIATION_REQUIRED", "Check the restore receipt before writing again.")
	e.Details = map[string]any{"operationId": op}
	return e
}

// ExportRepository sends only the approved collaboration projection alongside portable Git data.
func (s *Service) ExportRepository(ctx context.Context, a Scope, repo string, w io.Writer) error {
	r, err := s.backupAdmin(ctx, a, repo)
	if err != nil {
		return err
	}
	data, err := s.store.BackupMetadata(ctx, r)
	if err != nil {
		return err
	}
	perms, err := RepositoryPermissions(ctx, s.store, r, a.User.String())
	if err != nil {
		return err
	}
	selection, err := SelectExport(data, perms[ActionRelease])
	if err != nil {
		return err
	}
	return hostError(s.host.ExportRepository(ctx, r, a.User.String(), selection, w))
}

// GetBackupSchedule returns disabled defaults for an unconfigured repository.
func (s *Service) GetBackupSchedule(ctx context.Context, a Scope, repo string) (BackupSchedule, error) {
	r, err := s.backupAdmin(ctx, a, repo)
	if err != nil {
		return BackupSchedule{}, err
	}
	return s.store.GetBackupSchedule(ctx, r)
}

// PutBackupSchedule invalidates the old timer even when the interval stays unchanged.
func (s *Service) PutBackupSchedule(ctx context.Context, a Scope, repo string, enabled bool, hours, retain int32) (BackupSchedule, error) {
	r, err := s.backupAdmin(ctx, a, repo)
	if err != nil {
		return BackupSchedule{}, err
	}
	if hours < 1 || hours > 720 || retain < 1 || retain > 100 {
		return BackupSchedule{}, apperr.InvalidArgument("INVALID_BACKUP_SCHEDULE", "Invalid backup interval or retention count.")
	}
	return s.store.PutBackupSchedule(ctx, r, BackupSchedule{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, UpdatedBy: a.User.String(), Enabled: enabled, IntervalHours: hours, RetainCount: retain})
}

// ExecuteBackup rechecks the schedule owner and claims the durable timer exactly once.
func (s *Service) ExecuteBackup(ctx context.Context, t BackupTask) error {
	r, err := s.store.ByID(ctx, t.WorkspaceID, t.RepositoryID)
	if err != nil {
		return err
	}
	schedule, err := s.store.GetBackupSchedule(ctx, r)
	if err != nil || !schedule.Enabled || schedule.ScheduledOperationID != t.OperationID {
		return err
	}
	if r.RestoreOperationID != "" {
		return &RetryAfterError{Delay: 30 * time.Second}
	}
	a := Scope{Workspace: id.WorkspaceID(t.WorkspaceID), User: id.UserID(schedule.UpdatedBy)}
	r, err = s.backupAdmin(ctx, a, r.ID)
	if app, ok := apperr.As(err); ok && (app.Kind == apperr.KindForbidden || app.Kind == apperr.KindNotFound) {
		return s.store.DisableBackupTimer(ctx, t)
	}
	if err != nil {
		return err
	}
	saved, err := s.capture(ctx, r, point(r, schedule.UpdatedBy, "scheduled", t.OperationID))
	if app, ok := apperr.As(err); ok && app.Code == "REPOSITORY_RESTORING" {
		return &RetryAfterError{Delay: 30 * time.Second}
	}
	if saved.Status == "failed" {
		return nil
	}
	return err
}
