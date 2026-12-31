package delivery

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"solomast/internal/platform/apperr"
)

// Templates pins the exact initialization choices across provisioning retries.
type Templates struct {
	InitReadme        bool   `json:"initReadme"`
	GitignoreTemplate string `json:"gitignoreTemplate,omitempty"`
	LicenseTemplate   string `json:"licenseTemplate,omitempty"`
}

// Valid restricts templates to built-in content, never client-supplied paths.
func (t Templates) Valid() bool {
	switch t.GitignoreTemplate {
	case "", "go", "node", "python", "rust", "java", "generic":
	default:
		return false
	}
	switch t.LicenseTemplate {
	case "", "mit", "apache-2.0", "bsd-3-clause", "gpl-3.0":
		return true
	}
	return false
}

// Templates returns the original choices, independent of subsequent pushes.
func (r Repository) Templates() Templates {
	return Templates{r.InitReadme, r.GitignoreTemplate, r.LicenseTemplate}
}

// CreateOptions describes an initially private repository.
type CreateOptions struct {
	Name, DefaultBranch, Description string
	Templates                        Templates
}

// ListFilter restricts visible results before pagination.
type ListFilter struct {
	IncludeArchived, IncludeDeleted bool
}

// RepositoryPatch distinguishes an omitted description from an explicit clear.
type RepositoryPatch struct {
	Name, Description, Homepage, Visibility, DefaultBranch *string
	Topics                                                 *[]string
	AllowPrivateFork                                       *bool
	ConfirmPublicHistory                                   bool
}

// Metadata groups fields that can be changed atomically without Git I/O.
type Metadata struct {
	Name, Description, Homepage, Visibility string
	Topics                                  []string
	EditDetails, EditVisibility             bool
	AllowPrivateFork                        bool
}

// RepositoryStats reflects the live bare repository, including packed objects.
type RepositoryStats struct {
	StorageBytes int64 `json:"storageBytes"`
	ObjectCount  int64 `json:"objectCount"`
	BranchCount  int   `json:"branchCount"`
	TagCount     int   `json:"tagCount"`
}

// DeletePreview keeps unknown disk statistics distinct from an empty repository.
type DeletePreview struct {
	Name, Visibility      string
	ActiveCredentialCount int64
	Stats                 *RepositoryStats
}

// NameTaken conceals whether a clone path is retired or currently occupied.
func NameTaken() error {
	return apperr.Conflict("REPOSITORY_NAME_TAKEN", "Repository name is unavailable.")
}

var topicPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,34}$`)

func validDescription(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= 1000
}

func normalizeHomepage(s string) (string, bool) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return "", true
	}
	if !utf8.ValidString(trimmed) || len(trimmed) > 255 || strings.ContainsAny(trimmed, " \t\r\n\x00") {
		return "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}
	return trimmed, true
}

func normalizeTopics(raw []string) ([]string, bool) {
	if len(raw) > 20 {
		return nil, false
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		slug := strings.ToLower(strings.TrimSpace(item))
		if !topicPattern.MatchString(slug) {
			return nil, false
		}
		if _, dup := seen[slug]; dup {
			continue
		}
		seen[slug] = struct{}{}
		out = append(out, slug)
	}
	return out, true
}

func (r Repository) ready() error {
	if r.DeletedAt != nil {
		return Missing()
	}
	if r.State != "ready" {
		return apperr.Conflict("REPOSITORY_NOT_READY", "Repository is not ready.")
	}
	return nil
}

// RepositoryRestoring blocks competing writers until the original operation has a durable receipt.
func RepositoryRestoring() error {
	return apperr.Conflict("REPOSITORY_RESTORING", "The repository is awaiting restore verification.")
}

func (r Repository) writable() error {
	if r.RestoreOperationID != "" {
		return RepositoryRestoring()
	}
	if err := r.ready(); err != nil {
		return err
	}
	if r.ArchivedAt != nil {
		return apperr.Conflict("REPOSITORY_ARCHIVED", "Unarchive the repository before writing.")
	}
	return nil
}

// Edit requires explicit consent before publishing history and isolates the Git write from metadata edits.
func (s *Service) Edit(ctx context.Context, a Scope, repo string, patch RepositoryPatch) (Repository, error) {
	action := ActionAdmin
	if patch.Visibility != nil {
		action = ActionPublish
	}
	r, perms, err := s.repoAccess(ctx, a, repo, action, false)
	if err != nil {
		return Repository{}, err
	}
	details := patch.Name != nil || patch.Description != nil || patch.Homepage != nil || patch.Topics != nil || patch.AllowPrivateFork != nil
	if (details || patch.DefaultBranch != nil) && !perms[ActionAdmin] {
		return Repository{}, forbidden()
	}
	if err := r.writable(); err != nil {
		return Repository{}, err
	}
	metadata := details || patch.Visibility != nil
	if patch.DefaultBranch != nil {
		if metadata || !ValidBranch(*patch.DefaultBranch) {
			return Repository{}, apperr.InvalidArgument("INVALID_DEFAULT_BRANCH", "Specify an existing branch in a separate request.")
		}
		// The private v1 HEAD request calls its principal ownerId. Send the actor
		// on a copy so the host can recheck admin rights and audit the actual user.
		request := r
		request.OwnerID = a.User.String()
		if err := s.host.SetDefaultBranch(ctx, request, *patch.DefaultBranch); err != nil {
			return Repository{}, hostError(err)
		}
		return s.Get(ctx, a, repo)
	}
	if !metadata || patch.Name != nil && !ValidName(*patch.Name) || patch.Description != nil && !validDescription(*patch.Description) {
		return Repository{}, apperr.InvalidArgument("INVALID_REPOSITORY", "Specify valid repository metadata.")
	}
	nextTopics := r.Topics
	if nextTopics == nil {
		nextTopics = []string{}
	}
	if patch.Topics != nil {
		normalized, ok := normalizeTopics(*patch.Topics)
		if !ok {
			return Repository{}, apperr.InvalidArgument("INVALID_TOPICS", "Topics must contain up to 20 lowercase slugs.")
		}
		nextTopics = normalized
	}
	nextHomepage := r.Homepage
	if patch.Homepage != nil {
		normalized, ok := normalizeHomepage(*patch.Homepage)
		if !ok {
			return Repository{}, apperr.InvalidArgument("INVALID_HOMEPAGE", "Homepage must be a valid http or https URL.")
		}
		nextHomepage = normalized
	}
	next := Metadata{
		Name: r.Name, Description: r.Description, Homepage: nextHomepage, Topics: nextTopics, Visibility: r.Visibility,
		AllowPrivateFork: ruleValue(patch.AllowPrivateFork, r.AllowPrivateFork), EditDetails: details, EditVisibility: patch.Visibility != nil,
	}
	if patch.Name != nil {
		next.Name = *patch.Name
	}
	if patch.Description != nil {
		next.Description = *patch.Description
	}
	if patch.Visibility != nil {
		next.Visibility = *patch.Visibility
		if r.ForkPrivateUpstream && next.Visibility == "public" {
			return Repository{}, apperr.Forbidden("PRIVATE_UPSTREAM_FORK", "A fork of a private repository must remain private.")
		}
		if next.Visibility != "private" && (next.Visibility != "public" || !patch.ConfirmPublicHistory) {
			return Repository{}, apperr.InvalidArgument("INVALID_VISIBILITY", "Public history must be explicitly confirmed.")
		}
	}
	updated, err := s.store.Edit(ctx, r, a.User.String(), next)
	if err != nil {
		return Repository{}, err
	}
	return s.enrichOne(ctx, a.User.String(), updated)
}

// SetStar bookmarks or unbookmarks a readable repository for the current member.
func (s *Service) SetStar(ctx context.Context, a Scope, repo string, starred bool) (StarStatus, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return StarStatus{}, err
	}
	return s.store.SetStar(ctx, r, a.User.String(), starred)
}

// SetArchived switches write admission without moving the repository.
func (s *Service) SetArchived(ctx context.Context, a Scope, repo string, archive bool) (Repository, error) {
	r, err := s.authorizeRepo(ctx, a, repo, ActionAdmin)
	if err != nil {
		return Repository{}, err
	}
	if err := r.ready(); err != nil {
		return Repository{}, err
	}
	if (r.ArchivedAt != nil) == archive {
		return s.enrichOne(ctx, a.User.String(), r)
	}
	updated, err := s.store.SetArchived(ctx, r, a.User.String(), archive)
	if err != nil {
		return Repository{}, err
	}
	return s.enrichOne(ctx, a.User.String(), updated)
}

// Stats requests live counts only for an accessible, published repository.
func (s *Service) Stats(ctx context.Context, a Scope, repo string) (RepositoryStats, error) {
	r, err := s.Get(ctx, a, repo)
	if err != nil {
		return RepositoryStats{}, err
	}
	if err := r.ready(); err != nil {
		return RepositoryStats{}, err
	}
	stats, err := s.host.Stats(ctx, r)
	return stats, hostError(err)
}

// PreviewDeletion reports the database impact even when hosting is unavailable.
func (s *Service) PreviewDeletion(ctx context.Context, a Scope, repo string) (DeletePreview, error) {
	r, err := s.authorizeRepo(ctx, a, repo, ActionAdmin)
	if err != nil {
		return DeletePreview{}, err
	}
	if err := r.ready(); err != nil {
		return DeletePreview{}, err
	}
	count, err := s.store.ActiveCredentialCount(ctx, r)
	if err != nil {
		return DeletePreview{}, err
	}
	preview := DeletePreview{Name: r.Name, Visibility: r.Visibility, ActiveCredentialCount: count}
	stats, err := s.host.Stats(ctx, r)
	if err == nil {
		preview.Stats = &stats
	} else {
		err = hostError(err)
		if app, ok := apperr.As(err); !ok || app.Kind != apperr.KindUnavailable {
			return DeletePreview{}, err
		}
	}
	return preview, nil
}

// Delete requires the current name so a stale preview cannot delete a renamed repository.
func (s *Service) Delete(ctx context.Context, a Scope, repo, confirmName string) error {
	r, err := s.authorizeRepo(ctx, a, repo, ActionAdmin)
	if err != nil {
		return err
	}
	if err := r.ready(); err != nil {
		return err
	}
	if confirmName != r.Name {
		return apperr.InvalidArgument("INVALID_CONFIRMATION", "Confirm the current repository name.")
	}
	return s.store.Delete(ctx, r, a.User.String())
}

// Restore only reopens a deleted repository and leaves all credentials revoked.
func (s *Service) Restore(ctx context.Context, a Scope, repo string, name *string) (Repository, error) {
	r, _, err := s.repoAccess(ctx, a, repo, ActionAdmin, true)
	if err != nil {
		return Repository{}, err
	}
	if r.DeletedAt == nil {
		return Repository{}, apperr.Conflict("REPOSITORY_NOT_DELETED", "Repository is not deleted.")
	}
	if name == nil {
		name = &r.Name
	}
	if !ValidName(*name) {
		return Repository{}, apperr.InvalidArgument("INVALID_REPOSITORY", "Invalid repository name.")
	}
	restored, err := s.store.Restore(ctx, r, a.User.String(), *name)
	if err != nil {
		return Repository{}, err
	}
	return s.enrichOne(ctx, a.User.String(), restored)
}
