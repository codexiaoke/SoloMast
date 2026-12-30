package delivery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"solomast/internal/access"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/system"
)

// ErrImportFailed means the attempt has a durable terminal failure and should not be replayed.
var ErrImportFailed = errors.New("repository import failed")

// SecretResolver keeps vault authorization and decryption in the access domain.
type SecretResolver interface {
	ListSecrets(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, kind access.SecretKind) ([]access.SecretSummary, error)
	CanUseSecret(context.Context, id.UserID, id.WorkspaceID, id.SecretID) error
	ResolveSecretValue(context.Context, id.UserID, id.WorkspaceID, id.SecretID) (string, error)
}

// ImportHosting deliberately excludes policy overrides and arbitrary commands.
type ImportHosting interface {
	ProbeRemote(context.Context, RemoteLocator, RemoteAuth) (RemoteProbeResult, error)
	StageImport(context.Context, string, Repository, RemoteLocator, ImportSelection, RemoteAuth) (ImportVerification, error)
	PublishStagedImport(context.Context, string, Repository) error
	CleanupStaging(context.Context, string) error
}

// ImportSource carries a vault reference, never the resolved credential.
type ImportSource struct {
	URL, SecretID, AuthUsername, SSHKnownHost, SSHHostFingerprint string
}

// ImportInput optionally pins a previous preview while choosing refs to migrate.
type ImportInput struct {
	ImportSource
	TargetName, DefaultBranch, Description, PreviewID string
	Branches, Tags                                    []string
}

// RepositoryImport retains a stable target and a new operation and task per attempt.
type RepositoryImport struct {
	ID, WorkspaceID, OwnerID, RepositoryID, OperationID, TaskID string
	TargetName, DefaultBranch, Description                      string
	Source                                                      ImportSource
	RequiresSecret                                              bool
	Selection                                                   ImportSelection
	Status, ErrorCode, ErrorMessage                             string
	Verification                                                *ImportVerification
	CreatedAt, UpdatedAt                                        time.Time
	FinishedAt                                                  *time.Time
}

func (i RepositoryImport) target() Repository {
	return Repository{ID: i.RepositoryID, WorkspaceID: i.WorkspaceID, OwnerID: i.OwnerID, Name: i.TargetName,
		DefaultBranch: i.DefaultBranch, Description: i.Description, State: "provisioning", Visibility: "private"}
}

// CurrentStep distinguishes the irreversible publication window from a cancelable fetch.
func (i RepositoryImport) CurrentStep() string {
	if i.Status != "running" {
		return i.Status
	}
	if i.Verification != nil {
		return "publishing"
	}
	return "fetching_and_verifying"
}

// ImportStore guards each transition by workspace, owner and operation.
type ImportStore interface {
	GetImport(context.Context, Scope, string) (RepositoryImport, error)
	ListImports(context.Context, Scope, int32, int32) ([]RepositoryImport, error)
	ClaimImport(context.Context, RepositoryImport) error
	FenceImportPublication(context.Context, RepositoryImport) error
	FinishImport(context.Context, RepositoryImport) (RepositoryImport, error)
}

// ImportTasks keeps progress and cancellation on the existing task center.
type ImportTasks interface {
	RequestCancelTask(context.Context, id.UserID, id.WorkspaceID, id.TaskID) (system.BackgroundTask, error)
	UpdateTaskProgress(context.Context, id.WorkspaceID, id.TaskID, string, *int16) (system.BackgroundTask, error)
}

// EnqueueImport writes the reservation inside the task's transactional enqueue hook.
type EnqueueImport func(context.Context, RepositoryImport, string) (system.BackgroundTask, error)

// ImportService coordinates short transitions around potentially long host operations.
type ImportService struct {
	store   ImportStore
	access  Membership
	secrets SecretResolver
	host    ImportHosting
	tasks   ImportTasks
	enqueue EnqueueImport
}

// NewImportService binds the panel's permission, vault and job adapters.
func NewImportService(store ImportStore, access Membership, secrets SecretResolver, host ImportHosting, tasks ImportTasks, enqueue EnqueueImport) *ImportService {
	return &ImportService{store, access, secrets, host, tasks, enqueue}
}

// ImportChanged protects newer attempts and already published repositories.
func ImportChanged() error {
	return apperr.Conflict("IMPORT_CHANGED", "Import cannot be changed in its current state.")
}

// ImportMissing conceals other owners' attempts.
func ImportMissing() error {
	return apperr.NotFound("IMPORT_NOT_FOUND", "Repository import not found.")
}

func invalidImport() error {
	return apperr.InvalidArgument("INVALID_GIT_IMPORT", "Invalid import target, source or selection.")
}

// PreviewID lets clients confirm the exact advertisement without trusting client-supplied OIDs.
func (p RemoteProbeResult) PreviewID() string {
	data, _ := json.Marshal(p)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *ImportService) checkSecret(ctx context.Context, a Scope, src ImportSource, required bool) error {
	if src.SecretID == "" {
		if required {
			return apperr.NotFound("SECRET_NOT_FOUND", "Import credential is no longer available.")
		}
		return nil
	}
	key, err := id.ParseSecret(src.SecretID)
	if err != nil {
		return invalidImport()
	}
	return checkGitSecret(ctx, s.secrets, a.User, a.Workspace, key, true)
}

// Signing stays local, but a Git password or SSH key can be sent to an arbitrary host.
func checkGitSecret(ctx context.Context, vault SecretResolver, actor id.UserID, ws id.WorkspaceID, key id.SecretID, outbound bool) error {
	if err := vault.CanUseSecret(ctx, actor, ws, key); err != nil {
		return err
	}
	items, err := vault.ListSecrets(ctx, actor, ws, access.SecretKindGeneric)
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.ID == key && item.WorkspaceID == ws && item.Kind == access.SecretKindGeneric &&
			(!outbound || item.Scope == access.SecretScopePersonal && item.OwnerUserID == actor) {
			return nil
		}
	}
	return apperr.Forbidden("SECRET_PURPOSE_FORBIDDEN", "This secret cannot be used for this Git operation.")
}

func (s *ImportService) auth(ctx context.Context, a Scope, src ImportSource, required bool) (RemoteLocator, RemoteAuth, error) {
	loc, err := ParseRemoteLocator(src.URL)
	var auth RemoteAuth
	if err != nil || len(src.AuthUsername) > 256 || strings.ContainsAny(src.AuthUsername, ":\r\n\x00") ||
		len(src.SSHKnownHost) > 16384 || len(src.SSHHostFingerprint) > 128 || strings.ContainsAny(src.SSHKnownHost+src.SSHHostFingerprint, "\r\n\x00") ||
		loc.Scheme == "https" && (src.SSHKnownHost != "" || src.SSHHostFingerprint != "" || src.AuthUsername != "" && src.SecretID == "") ||
		loc.Scheme == "ssh" && (src.AuthUsername != "" || src.SecretID == "" || src.SSHKnownHost == "" && src.SSHHostFingerprint == "") {
		return loc, auth, invalidImport()
	}
	if err = s.checkSecret(ctx, a, src, required); err != nil || src.SecretID == "" {
		return loc, auth, err
	}
	value, err := s.secrets.ResolveSecretValue(ctx, a.User, a.Workspace, id.SecretID(src.SecretID))
	if err != nil {
		return loc, auth, err
	}
	if loc.Scheme == "ssh" {
		auth.SSHPrivateKey, auth.KnownHostLine, auth.HostKeyFingerprint = []byte(value), src.SSHKnownHost, src.SSHHostFingerprint
	} else {
		auth.Username, auth.Token = src.AuthUsername, value
		if auth.Username == "" {
			auth.Username = "git"
		}
	}
	return loc, auth, nil
}

// PreviewImport probes a policy-checked source without reserving a target.
func (s *ImportService) PreviewImport(ctx context.Context, a Scope, src ImportSource) (RemoteProbeResult, error) {
	if err := s.access.CanWriteWorkspace(ctx, a.User, a.Workspace); err != nil {
		return RemoteProbeResult{}, err
	}
	l, auth, err := s.auth(ctx, a, src, false)
	if err != nil {
		return RemoteProbeResult{}, err
	}
	defer clear(auth.SSHPrivateKey)
	p, err := s.host.ProbeRemote(ctx, l, auth)
	if err != nil || p.Locator != l {
		return RemoteProbeResult{}, apperr.Unavailable("GIT_PROBE_FAILED", "Cannot verify source. Check the address, credential and outbound policy.", nil)
	}
	return p, nil
}

func selectedNames(refs []RemoteRef, names []string, prefix string, all bool) ([]string, error) {
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		if !strings.HasPrefix(name, "refs/") {
			name = prefix + name
		}
		if wanted[name] {
			return nil, invalidImport()
		}
		wanted[name] = true
	}
	selected := make([]string, 0, len(names))
	for _, ref := range refs {
		if all || wanted[ref.Name] {
			selected = append(selected, ref.Name)
			delete(wanted, ref.Name)
		}
	}
	if len(wanted) > 0 {
		return nil, invalidImport()
	}
	return selected, nil
}

func importSelection(in ImportInput, p RemoteProbeResult) (ImportSelection, string, error) {
	all := len(in.Branches) == 0 && len(in.Tags) == 0
	branches, err := selectedNames(p.Branches, in.Branches, "refs/heads/", all)
	if err != nil {
		return ImportSelection{}, "", err
	}
	tags, err := selectedNames(p.Tags, in.Tags, "refs/tags/", all)
	if err != nil {
		return ImportSelection{}, "", err
	}
	branch := in.DefaultBranch
	if branch == "" {
		branch = p.DefaultBranch
	}
	found := slices.Contains(branches, "refs/heads/"+branch)
	if !found && len(branches) > 0 {
		if in.DefaultBranch != "" {
			return ImportSelection{}, "", invalidImport()
		}
		branch = strings.TrimPrefix(branches[0], "refs/heads/")
	}
	if branch == "" {
		branch = "main"
	}
	if !ValidBranch(branch) {
		return ImportSelection{}, "", invalidImport()
	}
	return ImportSelection{Branches: branches, Tags: tags, Snapshot: &p}, branch, nil
}

// StartImport confirms source identities before opening the reservation transaction.
func (s *ImportService) StartImport(ctx context.Context, a Scope, in ImportInput) (RepositoryImport, error) {
	if !ValidName(in.TargetName) || !validDescription(in.Description) || in.DefaultBranch != "" && !ValidBranch(in.DefaultBranch) {
		return RepositoryImport{}, invalidImport()
	}
	p, err := s.PreviewImport(ctx, a, in.ImportSource)
	if err != nil {
		return RepositoryImport{}, err
	}
	if in.PreviewID != "" && in.PreviewID != p.PreviewID() {
		return RepositoryImport{}, apperr.Conflict("REF_CHANGED", "Source changed. Preview again.")
	}
	selection, branch, err := importSelection(in, p)
	if err != nil {
		return RepositoryImport{}, err
	}
	in.URL = p.Locator.RedactedURL()
	imp := RepositoryImport{ID: id.NewGitImport(), WorkspaceID: a.Workspace.String(), OwnerID: a.User.String(),
		RepositoryID: id.NewRepository(), OperationID: id.NewOperation().String(), TargetName: in.TargetName, DefaultBranch: branch,
		Description: in.Description, Source: in.ImportSource, RequiresSecret: in.SecretID != "", Selection: selection, Status: "queued"}
	task, err := s.enqueue(ctx, imp, "")
	if err != nil {
		return RepositoryImport{}, err
	}
	imp.TaskID = task.ID.String()
	return imp, nil
}

// ListImports applies owner isolation before pagination.
func (s *ImportService) ListImports(ctx context.Context, a Scope, limit, offset int) ([]RepositoryImport, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 1000000 {
		return nil, apperr.InvalidArgument("INVALID_PAGE", "Invalid import pagination.")
	}
	if err := s.access.CanReadWorkspace(ctx, a.User, a.Workspace); err != nil {
		return nil, err
	}
	return s.store.ListImports(ctx, a, int32(limit), int32(offset))
}

// GetImport never resolves credentials while serving a report.
func (s *ImportService) GetImport(ctx context.Context, a Scope, key string) (RepositoryImport, error) {
	if !id.ValidGitImport(key) {
		return RepositoryImport{}, ImportMissing()
	}
	if err := s.access.CanReadWorkspace(ctx, a.User, a.Workspace); err != nil {
		return RepositoryImport{}, err
	}
	return s.store.GetImport(ctx, a, key)
}

// CancelImport seals the attempt before interrupting River so no late worker may publish it.
func (s *ImportService) CancelImport(ctx context.Context, a Scope, key string) (RepositoryImport, error) {
	return s.CancelImportTask(ctx, a, key, "")
}

// CancelImportTask pins a task-center cancellation to the attempt the caller saw.
func (s *ImportService) CancelImportTask(ctx context.Context, a Scope, key string, task id.TaskID) (RepositoryImport, error) {
	if err := s.access.CanWriteWorkspace(ctx, a.User, a.Workspace); err != nil {
		return RepositoryImport{}, err
	}
	imp, err := s.GetImport(ctx, a, key)
	if err != nil {
		return RepositoryImport{}, err
	}
	if !task.IsZero() && task.String() != imp.TaskID {
		return RepositoryImport{}, ImportChanged()
	}
	active := imp.Status == "queued" || imp.Status == "running"
	if imp.Status != "canceled" {
		if !active && imp.Status != "partial" {
			return RepositoryImport{}, ImportChanged()
		}
		imp.Status = "canceled"
		imp, err = s.store.FinishImport(ctx, imp)
		if err != nil {
			return RepositoryImport{}, err
		}
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 35*time.Second)
	defer cancel()
	if active {
		_, err = s.tasks.RequestCancelTask(finish, a.User, a.Workspace, id.TaskID(imp.TaskID))
	}
	if e := s.host.CleanupStaging(finish, imp.OperationID); e != nil {
		return RepositoryImport{}, Offline(nil)
	}
	if app, ok := apperr.As(err); ok && app.Code == "TASK_ALREADY_FINISHED" {
		err = nil
	}
	return imp, err
}

// RetryImport keeps the reviewed snapshot and never gives a new job the old operation ID.
func (s *ImportService) RetryImport(ctx context.Context, a Scope, key string) (RepositoryImport, error) {
	if err := s.access.CanWriteWorkspace(ctx, a.User, a.Workspace); err != nil {
		return RepositoryImport{}, err
	}
	imp, err := s.GetImport(ctx, a, key)
	if err != nil {
		return RepositoryImport{}, err
	}
	if imp.Status != "failed" && imp.Status != "canceled" && imp.Status != "partial" {
		return RepositoryImport{}, ImportChanged()
	}
	if err = s.checkSecret(ctx, a, imp.Source, imp.RequiresSecret); err != nil {
		return RepositoryImport{}, err
	}
	if err = s.host.CleanupStaging(ctx, imp.OperationID); err != nil {
		return RepositoryImport{}, Offline(nil)
	}
	prev := imp.OperationID
	imp.OperationID = id.NewOperation().String()
	if _, err = s.enqueue(ctx, imp, prev); err != nil {
		return RepositoryImport{}, err
	}
	return s.GetImport(ctx, a, key)
}

func (s *ImportService) stage(ctx context.Context, a Scope, i RepositoryImport) (ImportVerification, error) {
	// A queued worker cannot rely on the owner's permissions at confirmation time.
	if err := s.access.CanWriteWorkspace(ctx, a.User, a.Workspace); err != nil {
		return ImportVerification{}, err
	}
	l, auth, err := s.auth(ctx, a, i.Source, i.RequiresSecret)
	if err != nil {
		return ImportVerification{}, err
	}
	defer clear(auth.SSHPrivateKey)
	return s.host.StageImport(ctx, i.OperationID, i.target(), l, i.Selection, auth)
}

func (s *ImportService) abort(ctx context.Context, i RepositoryImport, canceled bool, code, message string) error {
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 40*time.Second)
	defer cancel()
	i.Status, i.ErrorCode, i.ErrorMessage = "failed", code, message
	if canceled {
		i.Status, i.ErrorCode, i.ErrorMessage = "canceled", "", ""
	}
	if _, err := s.store.FinishImport(finish, i); err != nil {
		// The cancellation endpoint owns cleanup if it has already sealed this attempt.
		if app, ok := apperr.As(err); ok && app.Code == "IMPORT_CHANGED" {
			return system.ErrTaskCanceled
		}
		return errors.New("repository import status update pending")
	}
	if err := s.host.CleanupStaging(finish, i.OperationID); err != nil {
		return errors.New("repository import cleanup pending")
	}
	if canceled {
		return system.ErrTaskCanceled
	}
	return ErrImportFailed
}

// ExecuteImport consumes only identifiers from River and loads the authorized snapshot from storage.
func (s *ImportService) ExecuteImport(ctx context.Context, task system.BackgroundTask) (map[string]any, error) {
	a := Scope{User: task.ActorID, Workspace: task.WorkspaceID}
	i, err := s.store.GetImport(ctx, a, task.ResourceID)
	if err != nil {
		return nil, errors.New("cannot load Git import")
	}
	if i.OperationID != task.OperationID.String() || i.TaskID != task.ID.String() || i.Status == "canceled" {
		return nil, system.ErrTaskCanceled
	}
	if i.Status != "queued" && i.Status != "running" {
		if i.Status == "failed" {
			if err = s.host.CleanupStaging(ctx, i.OperationID); err != nil {
				return nil, errors.New("repository import cleanup pending")
			}
			return nil, ErrImportFailed
		}
		return map[string]any{"status": i.Status}, nil
	}
	if i.Status == "queued" {
		if err = s.store.ClaimImport(ctx, i); err != nil {
			if app, ok := apperr.As(err); ok && app.Code == "IMPORT_CHANGED" {
				return nil, system.ErrTaskCanceled
			}
			return nil, errors.New("cannot claim repository import")
		}
		i.Status = "running"
	}
	if i.Verification == nil {
		_, _ = s.tasks.UpdateTaskProgress(ctx, a.Workspace, task.ID, i.CurrentStep(), nil)
		v, e := s.stage(ctx, a, i)
		if e != nil || ctx.Err() != nil || !v.FsckPassed || v.OperationID != i.OperationID {
			return nil, s.abort(ctx, i, errors.Is(ctx.Err(), context.Canceled), "GIT_STAGE_FAILED", "Cannot fetch or verify the selected source.")
		}
		i.Verification = &v
		if !v.ReadyToPublish {
			i.Status = "partial"
			if _, err = s.store.FinishImport(ctx, i); err != nil {
				return nil, err
			}
			return map[string]any{"status": "partial"}, nil
		}
		// Recheck after the transfer. A cancellation that wins this conditional write
		// prevents rename; once the report is durable the operation is commit-only.
		err = s.access.CanWriteWorkspace(ctx, a.User, a.Workspace)
		if err == nil {
			err = s.checkSecret(ctx, a, i.Source, i.RequiresSecret)
		}
		if err == nil {
			err = s.store.FenceImportPublication(ctx, i)
			if err != nil && ctx.Err() == nil {
				// A missing acknowledgement is ambiguous. Never remove a staged repository
				// if another execution already holds the right to publish it.
				current, lookupErr := s.store.GetImport(ctx, a, i.ID)
				if lookupErr != nil {
					return nil, errors.New("cannot confirm repository import state")
				}
				if current.OperationID != i.OperationID || current.Status == "canceled" {
					return nil, system.ErrTaskCanceled
				}
				if current.Verification != nil {
					return nil, errors.New("repository import publication pending")
				}
			}
		}
		if err != nil {
			return nil, s.abort(ctx, i, errors.Is(ctx.Err(), context.Canceled), "GIT_IMPORT_REJECTED", "Import authorization or reservation changed.")
		}
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 75*time.Second)
	defer cancel()
	_, _ = s.tasks.UpdateTaskProgress(finish, a.Workspace, task.ID, i.CurrentStep(), nil)
	if err = s.host.PublishStagedImport(finish, i.OperationID, i.target()); err != nil {
		// A transport failure may occur after rename. The host can recognize a replay
		// by matching the reserved identity and verified refs under the writer lease.
		if _, rejected := errors.AsType[controlError](err); !rejected {
			err = s.host.PublishStagedImport(finish, i.OperationID, i.target())
		}
		if err != nil {
			return nil, s.abort(finish, i, false, "GIT_PUBLISH_FAILED", "Cannot publish the verified import.")
		}
	}
	i.Status = "succeeded"
	if _, err = s.store.FinishImport(finish, i); err != nil {
		return nil, errors.New("repository import publication receipt pending")
	}
	return map[string]any{"status": "succeeded"}, nil
}
