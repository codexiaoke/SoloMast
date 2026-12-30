package delivery

import (
	"context"
	"errors"
	"strings"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// MirrorTask identifies a single scheduled or explicitly requested operation.
type MirrorTask struct {
	WorkspaceID string `json:"workspaceId"`
	MirrorID    string `json:"mirrorId"`
	OperationID string `json:"operationId"`
}

// RepositoryMirror retains the reviewed scope and the last confirmed value of each ref.
type RepositoryMirror struct {
	ID, WorkspaceID, RepositoryID, CreatedBy string
	Direction                                MirrorDirection
	Remote                                   ImportSource
	MirrorScope
	Enabled, ConfirmExternalPublish, RequiresSecret bool
	SyncIntervalMinutes                             int32
	Status, ActiveOperationID, OperationActor       string
	ApprovedForceRefs, LastBaseline                 map[string]string
	LastResult                                      *MirrorSyncResult
	LastErrorCode, LastErrorMessage                 string
	LastSyncedAt, NextSyncAt                        *time.Time
	CreatedAt, UpdatedAt                            time.Time
}

// MirrorPatch keeps the remote and direction immutable across scope changes.
type MirrorPatch struct {
	SecretID, AuthUsername, SSHKnownHost, SSHHostFingerprint *string
	AllowedBranches, AllowedTags                             *[]string
	Enabled, ConfirmExternalPublish                          *bool
	SyncIntervalMinutes                                      *int32
}

// MirrorStore owns transactional configuration, operation claims and durable receipts.
type MirrorStore interface {
	MirrorConflict(context.Context, Repository, string, MirrorDirection) (bool, error)
	Mirrors(context.Context, Repository, string) ([]RepositoryMirror, error)
	SaveMirror(context.Context, Repository, string, RepositoryMirror, string, bool) (RepositoryMirror, error)
	QueueMirror(context.Context, Repository, RepositoryMirror) (RepositoryMirror, error)
	ClaimMirror(context.Context, MirrorTask) (RepositoryMirror, bool, error)
	FinishMirror(context.Context, RepositoryMirror) error
}

// MirrorHosting permits only a previously claimed operation to use transient credentials.
type MirrorHosting interface {
	SyncMirror(context.Context, Repository, MirrorTask, RemoteAuth) (MirrorSyncResult, error)
}

// MirrorService coordinates repository access and vault lookups outside database transactions.
type MirrorService struct {
	git     *Service
	store   MirrorStore
	secrets SecretResolver
	host    MirrorHosting
}

// NewMirrorService binds the repository, job and transport boundaries.
func NewMirrorService(git *Service, store MirrorStore, secrets SecretResolver, host MirrorHosting) *MirrorService {
	return &MirrorService{git, store, secrets, host}
}

// MirrorChanged rejects stale edits and attempts to replace an active operation.
func MirrorChanged() error {
	return apperr.Conflict("MIRROR_CHANGED", "Mirror changed or synchronization is in progress.")
}

// BidirectionalMirror rejects opposing relationships even if one is temporarily disabled.
func BidirectionalMirror() error {
	return apperr.Conflict("MIRROR_BIDIRECTIONAL_FORBIDDEN", "Remove the opposite mirror before changing direction.")
}

// PullMirrorReadOnly protects the replica until its administrator releases it.
func PullMirrorReadOnly() error {
	return apperr.Conflict("REPOSITORY_PULL_MIRROR_READONLY", "Pull mirror is read-only. Detach it before changing refs.")
}

func invalidMirror() error {
	return apperr.InvalidArgument("INVALID_GIT_MIRROR", "Check the mirror direction, remote, authentication, scope and interval.")
}

func (s *MirrorService) admin(ctx context.Context, a Scope, repo string) (Repository, error) {
	r, err := s.git.authorizeRepo(ctx, a, repo, ActionAdmin)
	if err == nil {
		err = r.ready()
	}
	return r, err
}

// ListMirrors reads reports without touching vault material.
func (s *MirrorService) ListMirrors(ctx context.Context, a Scope, repo string) ([]RepositoryMirror, error) {
	r, err := s.admin(ctx, a, repo)
	if err != nil {
		return nil, err
	}
	return s.store.Mirrors(ctx, r, "")
}

func (s *MirrorService) load(ctx context.Context, a Scope, repo, key string) (Repository, RepositoryMirror, error) {
	var m RepositoryMirror
	r, err := s.admin(ctx, a, repo)
	if err != nil {
		return r, m, err
	}
	if id.ValidGitMirror(key) {
		items, err := s.store.Mirrors(ctx, r, key)
		if err != nil {
			return r, m, err
		}
		if len(items) == 1 {
			m = items[0]
			if m.ActiveOperationID != "" {
				return r, m, MirrorChanged()
			}
			return r, m, nil
		}
	}
	return r, m, apperr.NotFound("MIRROR_NOT_FOUND", "Repository mirror not found.")
}

func validMirrorScope(names []string, prefix string) bool {
	if len(names) > 256 {
		return false
	}
	for _, name := range names {
		short := strings.TrimPrefix(name, prefix)
		if !validPattern(strings.TrimSuffix(short, "/")) {
			return false
		}
	}
	return true
}

func (s *MirrorService) configure(ctx context.Context, a Scope, r Repository, m *RepositoryMirror, p MirrorPatch) error {
	src := &m.Remote
	if p.SecretID != nil {
		src.SecretID = *p.SecretID
		m.RequiresSecret = src.SecretID != ""
	}
	if p.AuthUsername != nil {
		src.AuthUsername = *p.AuthUsername
	}
	if p.SSHKnownHost != nil {
		src.SSHKnownHost = *p.SSHKnownHost
	}
	if p.SSHHostFingerprint != nil {
		src.SSHHostFingerprint = *p.SSHHostFingerprint
	}
	if p.Enabled != nil {
		m.Enabled = *p.Enabled
	}
	if p.SyncIntervalMinutes != nil {
		m.SyncIntervalMinutes = *p.SyncIntervalMinutes
	}
	if p.AllowedBranches != nil {
		m.AllowedBranches = *p.AllowedBranches
	}
	if p.AllowedTags != nil {
		m.AllowedTags = *p.AllowedTags
	}
	if m.Direction == MirrorPush && (!m.ConfirmExternalPublish || p.AllowedBranches != nil || p.AllowedTags != nil || p.ConfirmExternalPublish != nil) {
		if p.ConfirmExternalPublish == nil || !*p.ConfirmExternalPublish {
			return apperr.InvalidArgument("MIRROR_PUBLISH_CONFIRMATION_REQUIRED", "Confirm external publication of the selected refs.")
		}
		m.ConfirmExternalPublish = true
	}
	loc, err := ParseRemoteLocator(src.URL)
	if err != nil || m.Direction != MirrorPull && m.Direction != MirrorPush ||
		m.SyncIntervalMinutes != 0 && (m.SyncIntervalMinutes < 5 || m.SyncIntervalMinutes > 10080) ||
		!validMirrorScope(m.AllowedBranches, "refs/heads/") || !validMirrorScope(m.AllowedTags, "refs/tags/") ||
		len(src.AuthUsername) > 256 || strings.ContainsAny(src.AuthUsername, ":\r\n\x00") ||
		len(src.SSHKnownHost) > 16384 || len(src.SSHHostFingerprint) > 128 || strings.ContainsAny(src.SSHKnownHost+src.SSHHostFingerprint, "\r\n\x00") ||
		loc.Scheme == "https" && (src.SSHKnownHost != "" || src.SSHHostFingerprint != "" || src.AuthUsername != "" && !m.RequiresSecret) ||
		loc.Scheme == "ssh" && (src.AuthUsername != "" || !m.RequiresSecret || src.SSHKnownHost == "" && src.SSHHostFingerprint == "") {
		return invalidMirror()
	}
	src.URL = loc.RedactedURL()
	if m.CreatedAt.IsZero() {
		conflict, err := s.store.MirrorConflict(ctx, r, loc.CanonicalKey(), m.Direction)
		if err != nil {
			return err
		}
		if conflict {
			return BidirectionalMirror()
		}
	}
	if src.SecretID != "" {
		key, err := id.ParseSecret(src.SecretID)
		if err != nil {
			return invalidMirror()
		}
		if err := s.secrets.CanUseSecret(ctx, a.User, a.Workspace, key); err != nil {
			return err
		}
		// Recurring jobs run as the creator and must never borrow another administrator's personal credential.
		if m.Enabled && m.SyncIntervalMinutes > 0 && m.CreatedBy != a.User.String() {
			return s.secrets.CanUseSecret(ctx, id.UserID(m.CreatedBy), a.Workspace, key)
		}
	}
	return nil
}

// CreateMirror locks the destination identity to its normalized credential-free address.
func (s *MirrorService) CreateMirror(ctx context.Context, a Scope, repo string, direction MirrorDirection, remote string, p MirrorPatch) (RepositoryMirror, error) {
	r, err := s.admin(ctx, a, repo)
	if err != nil {
		return RepositoryMirror{}, err
	}
	if err = r.writable(); err != nil {
		return RepositoryMirror{}, err
	}
	m := RepositoryMirror{ID: id.NewGitMirror(), WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, CreatedBy: a.User.String(),
		Remote: ImportSource{URL: remote}, Direction: direction, Enabled: true, Status: "idle", MirrorScope: MirrorScope{AllowedBranches: []string{}, AllowedTags: []string{}}}
	if err = s.configure(ctx, a, r, &m, p); err != nil {
		return RepositoryMirror{}, err
	}
	return s.store.SaveMirror(ctx, r, a.User.String(), m, "git.mirror.create", false)
}

// UpdateMirror preserves the last confirmed baseline and never resumes a paused sync implicitly.
func (s *MirrorService) UpdateMirror(ctx context.Context, a Scope, repo, key string, p MirrorPatch) (RepositoryMirror, error) {
	r, m, err := s.load(ctx, a, repo, key)
	if err != nil {
		return RepositoryMirror{}, err
	}
	if err = r.writable(); err != nil {
		return RepositoryMirror{}, err
	}
	if p == (MirrorPatch{}) {
		return RepositoryMirror{}, invalidMirror()
	}
	if err = s.configure(ctx, a, r, &m, p); err != nil {
		return RepositoryMirror{}, err
	}
	return s.store.SaveMirror(ctx, r, a.User.String(), m, "git.mirror.update", false)
}

// DeleteMirror removes only the relationship, leaving both repositories intact.
func (s *MirrorService) DeleteMirror(ctx context.Context, a Scope, repo, key string) error {
	r, m, err := s.load(ctx, a, repo, key)
	if err != nil {
		return err
	}
	_, err = s.store.SaveMirror(ctx, r, a.User.String(), m, "git.mirror.delete", true)
	return err
}

// DetachPullMirror releases the replica and records the final baseline even on removal.
func (s *MirrorService) DetachPullMirror(ctx context.Context, a Scope, repo, key string, remove bool) error {
	r, m, err := s.load(ctx, a, repo, key)
	if err != nil {
		return err
	}
	if m.Direction != MirrorPull || !m.Enabled {
		return MirrorChanged()
	}
	m.Enabled = false
	_, err = s.store.SaveMirror(ctx, r, a.User.String(), m, "git.mirror.detach", remove)
	return err
}

// TriggerMirrorSync binds approvals to the exact blocked targets the administrator reviewed.
func (s *MirrorService) TriggerMirrorSync(ctx context.Context, a Scope, repo, key string, approved map[string]string) (RepositoryMirror, error) {
	r, m, err := s.load(ctx, a, repo, key)
	if err != nil {
		return RepositoryMirror{}, err
	}
	if err = r.writable(); err != nil {
		return RepositoryMirror{}, err
	}
	if !m.Enabled {
		return RepositoryMirror{}, MirrorChanged()
	}
	if len(approved) > 0 {
		stale := apperr.Conflict("MIRROR_APPROVAL_CHANGED", "Review the blocked target before approving an overwrite.")
		if m.Status != "paused" || m.LastResult == nil || len(approved) > len(m.LastResult.Blocked) {
			return RepositoryMirror{}, stale
		}
		blocked := make(map[string]string, len(m.LastResult.Blocked))
		for _, ref := range m.LastResult.Blocked {
			blocked[ref.Name] = ref.TargetOID
		}
		for ref, oid := range approved {
			if oid == "" || blocked[ref] != oid || !m.Matches(ref) {
				return RepositoryMirror{}, stale
			}
		}
	}
	m.ActiveOperationID, m.OperationActor, m.ApprovedForceRefs = id.NewOperation().String(), a.User.String(), approved
	return s.store.QueueMirror(ctx, r, m)
}

func (s *MirrorService) sync(ctx context.Context, m RepositoryMirror, t MirrorTask) (MirrorSyncResult, error) {
	a := Scope{Workspace: id.WorkspaceID(t.WorkspaceID), User: id.UserID(m.OperationActor)}
	r, err := s.admin(ctx, a, m.RepositoryID)
	if err != nil {
		return MirrorSyncResult{}, err
	}
	if err = r.writable(); err != nil {
		return MirrorSyncResult{}, err
	}
	if m.RequiresSecret && m.Remote.SecretID == "" {
		return MirrorSyncResult{}, apperr.NotFound("SECRET_NOT_FOUND", "Mirror credential is unavailable.")
	}
	// Share the import transport's credential validation and ephemeral SSH key handling.
	resolver := ImportService{secrets: s.secrets}
	_, auth, err := resolver.auth(ctx, a, m.Remote, m.RequiresSecret)
	if err != nil {
		return MirrorSyncResult{}, err
	}
	defer clear(auth.SSHPrivateKey)
	return s.host.SyncMirror(ctx, r, t, auth)
}

// ExecuteMirrorSync persists only confirmed progress and safe errors. A rescued
// operation with an uncertain outcome must be inspected before another send.
func (s *MirrorService) ExecuteMirrorSync(ctx context.Context, t MirrorTask) error {
	m, claimed, err := s.store.ClaimMirror(ctx, t)
	if err != nil || m.ID == "" {
		return err
	}
	var result MirrorSyncResult
	if !claimed {
		err = errors.New("interrupted mirror operation")
	} else {
		result, err = s.sync(ctx, m, t)
	}
	m.LastErrorCode, m.LastErrorMessage = "", ""
	switch {
	case result.Partial || len(result.Blocked) > 0 || len(result.MissingLFS) > 0:
		m.Status = "paused"
		result.Partial = true
	case err != nil:
		m.Status = "failed"
		m.LastErrorCode, m.LastErrorMessage = "GIT_MIRROR_SYNC_FAILED", "Cannot synchronize the mirror. Check access, remote state and outbound policy."
		if app, ok := apperr.As(err); ok && app.Code == "SECRET_NOT_FOUND" {
			m.LastErrorCode, m.LastErrorMessage = "SECRET_NOT_FOUND", "Mirror credential is unavailable."
		}
	default:
		m.Status = "idle"
	}
	if m.Status != "failed" {
		if result.NewBaseline == nil {
			result.NewBaseline = m.LastBaseline
		}
		m.LastBaseline, m.LastResult = result.NewBaseline, &result
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return s.store.FinishMirror(finish, m)
}
