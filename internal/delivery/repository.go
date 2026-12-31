// Package delivery owns repository management and Git authorization rules.
package delivery

import (
	"context"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

// Repository is a workspace-owned registration, not a filesystem path.
type Repository struct {
	ID, WorkspaceID, OwnerID, Name, DefaultBranch, Visibility, State string
	CreatedAt                                                        time.Time
	Description                                                      string
	ArchivedAt, DeletedAt                                            *time.Time
	UpdatedAt                                                        time.Time
	InitReadme                                                       bool
	GitignoreTemplate, LicenseTemplate                               string
	ForkParentWorkspaceID, ForkParentRepositoryID                    *string
	ForkPrivateUpstream                                              bool
	PolicyVersion                                                    int64
	AllowPrivateFork                                                 bool
	Homepage                                                         string
	Topics                                                           []string
	StarCount                                                        int64
	Starred                                                          bool
	ForkCount                                                        int64
	RestoreOperationID                                               string
}

// Credential stores only a token digest or a public key fingerprint.
type Credential struct {
	ID, Kind, Fingerprint string
	Writable              bool
	ExpiresAt             time.Time
}

// AuthorizedCredential pins both identities across the transfer and its hook checks.
type AuthorizedCredential struct{ ID, UserID string }

// Ref pins a branch or tag to the current object.
type Ref struct{ Name, OID string }

// Change records the proposed values before native Git commits its refs.
type Change struct{ Ref, Old, New string }

// Push is an independently recoverable write intent.
type Push struct {
	ID, CredentialID, ActorID, Protocol string
	Changes                             []Change
}

// RepositorySocial summarizes per-repository social counts for the current caller.
type RepositorySocial struct {
	StarCount int64
	ForkCount int64
	Starred   bool
}

// StarStatus reports the caller's updated star state and total star count.
type StarStatus struct {
	Starred   bool  `json:"starred"`
	StarCount int64 `json:"starCount"`
}

// Store holds panel-side repository metadata and audited mutations.
type Store interface {
	BackupStore
	HasPullMirror(context.Context, Repository) (bool, error)
	ReleaseStore
	ListForks(ctx context.Context, parent Repository, actor string, limit, offset int32) ([]Repository, error)
	PullRequestStore
	CollaborationStore
	Reserve(context.Context, Repository) (Repository, error)
	Publish(context.Context, Repository, string) error
	ByID(context.Context, string, string) (Repository, error)
	ByName(context.Context, string, string) (Repository, error)
	List(context.Context, string, string, int32, int32, ListFilter) ([]Repository, error)
	Edit(context.Context, Repository, string, Metadata) (Repository, error)
	SetArchived(context.Context, Repository, string, bool) (Repository, error)
	Delete(context.Context, Repository, string) error
	Restore(context.Context, Repository, string, string) (Repository, error)
	SetStar(context.Context, Repository, string, bool) (StarStatus, error)
	RepositorySocial(context.Context, string, string, []string) (map[string]RepositorySocial, error)
	ActiveCredentialCount(context.Context, Repository) (int64, error)
	Issue(context.Context, Repository, string, Credential) error
	Credentials(context.Context, Repository, string, bool) ([]Credential, error)
	Revoke(context.Context, Repository, string, bool, string) error
}

// Hosting is the restricted control channel to the independent Git process.
type Hosting interface {
	BackupHosting
	LFSHosting
	AttachmentHosting
	ForkHosting
	BrowseHosting
	WriteHosting
	Prepare(context.Context, Repository) error
	SetDefaultBranch(context.Context, Repository, string) error
	Stats(context.Context, Repository) (RepositoryStats, error)
	Refs(context.Context, Repository) ([]Ref, error)
}

// Membership checks panel users separately from transport credentials.
type Membership interface {
	CanReadWorkspace(context.Context, id.UserID, id.WorkspaceID) error
	CanWriteWorkspace(context.Context, id.UserID, id.WorkspaceID) error
}

// Service coordinates management operations on a repository.
type Service struct {
	store  Store
	access Membership
	host   Hosting
}

// New assembles the panel's repository service.
func New(store Store, access Membership, host Hosting) *Service {
	return &Service{store: store, access: access, host: host}
}

// Scope binds a session to one workspace.
type Scope struct {
	User      id.UserID
	Username  string
	Workspace id.WorkspaceID
}

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,62}$`)
var branchPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]{0,126}$`)

// ValidName guarantees an unambiguous clone address.
func ValidName(name string) bool {
	return namePattern.MatchString(name) && !strings.HasSuffix(name, ".git") && !strings.HasSuffix(name, ".") && !strings.Contains(name, "..")
}

// ValidBranch limits initial branches to a portable subset of ref names.
func ValidBranch(s string) bool {
	if !branchPattern.MatchString(s) || strings.Contains(s, "..") || strings.HasSuffix(s, ".") || s == "HEAD" {
		return false
	}
	for p := range strings.SplitSeq(s, "/") {
		if p == "" || strings.HasPrefix(p, ".") || strings.HasSuffix(p, ".lock") {
			return false
		}
	}
	return true
}

// Missing conceals the existence of repositories from unauthorized callers.
func Missing() error { return apperr.NotFound("REPOSITORY_NOT_FOUND", "Repository not found.") }

// Offline reports a rejected or incomplete operation without exposing local paths.
func Offline(err error) error {
	return apperr.Unavailable("GIT_UNAVAILABLE", "Git hosting is unavailable. Check the application status.", err)
}

type controlError interface {
	error
	ControlStatus() (int, string)
}

func hostError(err error) error {
	if err == nil || errors.Is(err, context.Canceled) {
		return err
	}
	if conflict, ok := errors.AsType[*MergeConflictError](err); ok {
		problem := apperr.Conflict("MERGE_CONFLICT", "Resolve the conflicting files before retrying.")
		problem.Details = map[string]any{"conflictFiles": conflict.Files}
		return problem
	}
	if failure, ok := errors.AsType[controlError](err); ok {
		status, code := failure.ControlStatus()
		if code == "UNAVAILABLE" || status == http.StatusServiceUnavailable {
			return Offline(err)
		}
		switch status {
		case http.StatusForbidden:
			return apperr.Forbidden("FORBIDDEN", "You do not have permission for this repository action.")
		case http.StatusNotFound:
			switch code {
			case "GIT_BACKUP_NOT_FOUND":
				return BackupMissing()
			case "EMPTY_REPOSITORY":
				return apperr.NotFound(code, "Repository is empty.")
			case "REF_NOT_FOUND":
				return apperr.NotFound(code, "Revision not found.")
			case "PATH_NOT_FOUND":
				return apperr.NotFound(code, "Path not found.")
			}
			return Missing()
		case http.StatusRequestEntityTooLarge:
			if code == "REQUEST_TOO_LARGE" {
				return apperr.InvalidArgument(code, "Git request exceeds the size limit.")
			}
			if code == "FILE_TOO_LARGE" {
				return apperr.InvalidArgument(code, "Git data exceeds the read limit.")
			}
		case http.StatusConflict:
			switch code {
			case "REPOSITORY_RESTORING":
				return RepositoryRestoring()
			case "RESTORE_ATTACHMENT_CONFLICT":
				return apperr.Conflict(code, "An active attachment is missing or differs from the backup.")
			case "RESTORE_PREVIEW_STALE":
				return apperr.Conflict(code, "The restore preview is stale. Preview again.")
			case "RESTORE_NOT_APPLIED":
				return apperr.Conflict(code, "Restore was rejected before publication.")
			case "LFS_OBJECT_MISSING":
				return apperr.Conflict(code, "The source repository is missing required LFS objects.")
			case "GIT_BACKUP_NOT_READY":
				return unavailableBackup()
			case "GIT_OBJECT_FORMAT_MISMATCH":
				return apperr.Conflict(code, "The backup and repository use different Git object formats.")
			case "REPOSITORY_PULL_MIRROR_READONLY":
				return PullMirrorReadOnly()
			case "PULL_REQUEST_REQUIRED":
				return apperr.Conflict(code, "Submit changes through a pull request.")
			case "DELETE_DENIED":
				return apperr.Conflict(code, "Branch deletion is prohibited.")
			case "POLICY_CHANGED":
				return apperr.Conflict(code, "Repository policy changed. Reload and retry.")
			case "FORK_DIVERGED":
				return apperr.Conflict(code, "The branches have diverged. Merge the upstream changes manually.")
			case "REF_CHANGED":
				return apperr.Conflict(code, "The reference changed. Reload and retry.")
			case "REF_EXISTS":
				return apperr.Conflict(code, "The reference already exists.")
			case "PROTECTED_DEFAULT_BRANCH":
				return apperr.Conflict(code, "The default branch cannot be deleted.")
			case "MERGE_CONFLICT":
				return apperr.Conflict(code, "Resolve the conflicting files before retrying.")
			case "EMPTY_COMMIT":
				return apperr.Conflict(code, "The commit would make no changes.")
			case "PATH_EXISTS":
				return apperr.Conflict(code, "The path already exists.")
			case "NO_MERGE_BASE":
				return apperr.Conflict(code, "The revisions have no common ancestor.")
			case "GIT_BRANCH_NOT_FOUND":
				return apperr.Conflict(code, "The requested branch does not exist.")
			case "REPOSITORY_CHANGED":
				return apperr.Conflict(code, "Repository changed. Reload and retry.")
			case "REPOSITORY_ARCHIVED":
				return apperr.Conflict(code, "Unarchive the repository before writing.")
			}
			return apperr.Conflict("REPOSITORY_NOT_READY", "Repository is not ready.")
		case http.StatusBadRequest:
			switch code {
			case "NOT_A_FILE":
				return apperr.InvalidArgument(code, "A readable file is required.")
			case "NOT_A_DIRECTORY":
				return apperr.InvalidArgument(code, "A directory is required.")
			}
			return apperr.InvalidArgument("INVALID_GIT_REQUEST", "Invalid Git request.")
		}
	}
	if _, ok := errors.AsType[net.Error](err); ok {
		return Offline(err)
	}
	return err
}

// Create resumes the same owner's interrupted reservation without replacing existing data.
func (s *Service) Create(ctx context.Context, a Scope, input CreateOptions) (Repository, error) {
	name, branch := input.Name, input.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	if !ValidName(name) || !ValidBranch(branch) || !validDescription(input.Description) || !input.Templates.Valid() {
		return Repository{}, apperr.InvalidArgument("INVALID_REPOSITORY", "Invalid repository name, branch, description or template.")
	}
	if err := s.access.CanWriteWorkspace(ctx, a.User, a.Workspace); err != nil {
		return Repository{}, err
	}
	r, err := s.store.Reserve(ctx, Repository{
		ID:                id.NewRepository(),
		WorkspaceID:       a.Workspace.String(),
		OwnerID:           a.User.String(),
		Name:              name,
		DefaultBranch:     branch,
		Description:       input.Description,
		InitReadme:        input.Templates.InitReadme,
		GitignoreTemplate: input.Templates.GitignoreTemplate,
		LicenseTemplate:   input.Templates.LicenseTemplate,
	})
	if err != nil {
		return Repository{}, err
	}
	if r.ForkParentRepositoryID != nil || r.OwnerID != a.User.String() || r.Name != name || r.DeletedAt != nil || r.DefaultBranch != branch ||
		r.Description != input.Description || r.Templates() != input.Templates {
		return Repository{}, NameTaken()
	}
	if r.State == "ready" {
		return r, nil
	}
	if err := s.host.Prepare(ctx, r); err != nil {
		return Repository{}, hostError(err)
	}
	if err := s.store.Publish(ctx, r, a.User.String()); err != nil {
		return Repository{}, err
	}
	return s.Get(ctx, a, r.ID)
}

// Get returns metadata only for repositories visible to this member.
func (s *Service) Get(ctx context.Context, a Scope, repo string) (Repository, error) {
	r, err := s.authorizeRepo(ctx, a, repo, ActionRead)
	if err != nil {
		return Repository{}, err
	}
	return s.enrichOne(ctx, a.User.String(), r)
}

func (s *Service) enrichOne(ctx context.Context, actor string, r Repository) (Repository, error) {
	list, err := s.enrichSocial(ctx, r.WorkspaceID, actor, []Repository{r})
	if err != nil {
		return Repository{}, err
	}
	return list[0], nil
}

func (s *Service) enrichSocial(ctx context.Context, workspace, actor string, repos []Repository) ([]Repository, error) {
	if len(repos) == 0 {
		return repos, nil
	}
	ids := make([]string, len(repos))
	for i, r := range repos {
		ids[i] = r.ID
	}
	counts, err := s.store.RepositorySocial(ctx, workspace, actor, ids)
	if err != nil {
		return nil, err
	}
	for i := range repos {
		if c, ok := counts[repos[i].ID]; ok {
			repos[i].StarCount = c.StarCount
			repos[i].ForkCount = c.ForkCount
			repos[i].Starred = c.Starred
		}
		if repos[i].Topics == nil {
			repos[i].Topics = []string{}
		}
	}
	return repos, nil
}

func (s *Service) authorizeRepo(ctx context.Context, a Scope, repo string, action RepositoryAction) (Repository, error) {
	r, _, err := s.repoAccess(ctx, a, repo, action, false)
	return r, err
}

func (s *Service) repoAccess(ctx context.Context, a Scope, repo string, action RepositoryAction, restore bool) (Repository, EffectivePermissions, error) {
	if !id.ValidRepository(repo) {
		return Repository{}, nil, Missing()
	}
	check := s.access.CanReadWorkspace
	if action != ActionRead {
		check = s.access.CanWriteWorkspace
	}
	if err := check(ctx, a.User, a.Workspace); err != nil {
		return Repository{}, nil, err
	}
	r, err := s.store.ByID(ctx, a.Workspace.String(), repo)
	if err != nil {
		return Repository{}, nil, err
	}
	snapshot := r
	// Only recovery can evaluate the permissions that would apply after restoration.
	if restore && action == ActionAdmin {
		snapshot.DeletedAt = nil
	}
	// Preserve the archive conflict for authorized writers while still denying
	// readers who lack the action independently of the archive state.
	archivedWrite := r.ArchivedAt != nil && (action == ActionWrite || action == ActionPublish || action == ActionRelease)
	if archivedWrite {
		snapshot.ArchivedAt = nil
	}
	perms, err := RepositoryPermissions(ctx, s.store, snapshot, a.User.String())
	if err != nil {
		return Repository{}, nil, err
	}
	if !perms[ActionRead] || r.DeletedAt != nil && !perms[ActionAdmin] {
		return Repository{}, nil, Missing()
	}
	if !perms[action] {
		return Repository{}, nil, forbidden()
	}
	if archivedWrite {
		return Repository{}, nil, r.writable()
	}
	return r, perms, nil
}

func forbidden() error {
	return apperr.Forbidden("GIT_PERMISSION_DENIED", "You do not have permission for this repository action.")
}

// List filters on the principal before applying pagination.
func (s *Service) List(ctx context.Context, a Scope, limit, offset int, filter ListFilter) ([]Repository, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 1000000 {
		return nil, apperr.InvalidArgument("INVALID_PAGE", "Invalid repository pagination.")
	}
	if err := s.access.CanReadWorkspace(ctx, a.User, a.Workspace); err != nil {
		return nil, err
	}
	list, err := s.store.List(ctx, a.Workspace.String(), a.User.String(), int32(limit), int32(offset), filter)
	if err != nil {
		return nil, err
	}
	return s.enrichSocial(ctx, a.Workspace.String(), a.User.String(), list)
}

// Refs reads live refs rather than serving stale cached branch tips.
func (s *Service) Refs(ctx context.Context, a Scope, repo string) ([]Ref, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return nil, err
	}
	return browseResult(s.host.Refs(ctx, r))
}

// Issue creates an expiring credential and returns token material only once.
func (s *Service) Issue(ctx context.Context, a Scope, repo, kind, key string, writable bool, hours int) (Credential, string, error) {
	action := ActionRead
	if writable {
		action = ActionWrite
	}
	r, err := s.authorizeRepo(ctx, a, repo, action)
	if err != nil {
		return Credential{}, "", err
	}
	if err := r.writable(); err != nil {
		return Credential{}, "", err
	}
	invalid := apperr.InvalidArgument("INVALID_GIT_CREDENTIAL", "Invalid credential type, public key or expiry.")
	if hours < 1 || hours > 8760 {
		return Credential{}, "", invalid
	}
	c := Credential{ID: id.NewGitCredential(), Kind: kind, Writable: writable, ExpiresAt: time.Now().UTC().Add(time.Duration(hours) * time.Hour)}
	var token string
	switch kind {
	case "token":
		if key != "" {
			return Credential{}, "", invalid
		}
		token, err = crypto.RandomToken(32)
		if err != nil {
			return Credential{}, "", err
		}
		c.Fingerprint = crypto.HashToken(token)
	case "ssh":
		if len(key) > 16384 || strings.ContainsAny(strings.TrimSpace(key), "\r\n") {
			return Credential{}, "", invalid
		}
		pub, _, options, rest, parseErr := ssh.ParseAuthorizedKey([]byte(key))
		if parseErr != nil || len(options) != 0 || len(rest) != 0 {
			return Credential{}, "", invalid
		}
		if _, cert := pub.(*ssh.Certificate); cert {
			return Credential{}, "", invalid
		}
		c.Fingerprint = ssh.FingerprintSHA256(pub)
	default:
		return Credential{}, "", invalid
	}
	if err := s.store.Issue(ctx, r, a.User.String(), c); err != nil {
		return Credential{}, "", err
	}
	return c, token, nil
}

// Credentials lists active registrations without revealing plaintext credentials.
func (s *Service) Credentials(ctx context.Context, a Scope, repo string) ([]Credential, error) {
	r, perms, err := s.repoAccess(ctx, a, repo, ActionRead, false)
	if err != nil {
		return nil, err
	}
	return s.store.Credentials(ctx, r, a.User.String(), perms[ActionAdmin])
}

// Revoke invalidates a credential only within its owning repository.
func (s *Service) Revoke(ctx context.Context, a Scope, repo, credential string) error {
	r, perms, err := s.repoAccess(ctx, a, repo, ActionRead, false)
	if err != nil {
		return err
	}
	if !id.ValidGitCredential(credential) {
		return apperr.InvalidArgument("INVALID_CREDENTIAL_ID", "Invalid credential ID.")
	}
	return s.store.Revoke(ctx, r, a.User.String(), perms[ActionAdmin], credential)
}
