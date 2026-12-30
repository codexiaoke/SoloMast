package delivery

import (
	"context"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// MaxAttachmentSize limits a single release asset independently of the transport.
const MaxAttachmentSize = 256 << 20

// AttachmentDigest binds the declared length and hash to the uploaded bytes.
type AttachmentDigest struct {
	SizeBytes int64  `json:"sizeBytes"`
	SHA256    string `json:"sha256"`
}

// Valid rejects unbounded streams and noncanonical digests before disk access.
func (d AttachmentDigest) Valid() bool {
	return d.SizeBytes >= 0 && d.SizeBytes <= MaxAttachmentSize && ValidLFSOID(d.SHA256)
}

// Attachment identifies one immutable file independently of its display name.
type Attachment struct {
	ID, ReleaseID, Filename, ContentType string
	AttachmentDigest
	Public    bool
	CreatedAt time.Time
}

// Release preserves the publication snapshot even when the tag later disappears.
type Release struct {
	ID, TagName, TagOID, CommitOID, TagState, Title, Body string
	Draft, Prerelease                                     bool
	PublishedAt                                           *time.Time
	CreatedAt, UpdatedAt                                  time.Time
	Attachments                                           []Attachment
}

// ReleasePatch allows drafts to change target until publication.
type ReleasePatch struct {
	TagName, TargetRef, Title, Body *string
	Draft, Prerelease               *bool
}

// ReleaseFilter restricts draft and attachment visibility before pagination.
type ReleaseFilter struct {
	ID                            string
	IncludeDrafts, IncludePrivate bool
	Limit, Offset                 int32
}

// ReleaseStore commits metadata independently of large host transfers.
type ReleaseStore interface {
	Releases(context.Context, Repository, ReleaseFilter) ([]Release, error)
	ReleaseAttachment(context.Context, Repository, ReleaseFilter, string) (Attachment, error)
	SaveRelease(context.Context, Repository, string, Release) (Release, error)
	DeleteRelease(context.Context, Repository, string, string) ([]string, error)
	AddAttachment(context.Context, Repository, string, Attachment, time.Time) (Attachment, error)
	RemoveAttachment(context.Context, Repository, string, string, string) error
}

// AttachmentHosting keeps raw bytes outside panel storage and SQL transactions.
type AttachmentHosting interface {
	PutAttachment(context.Context, Repository, id.UserID, string, AttachmentDigest, io.Reader) (AttachmentDigest, error)
	OpenAttachment(context.Context, Repository, string) (io.ReadCloser, error)
	DeleteAttachment(context.Context, Repository, id.UserID, string) error
}

func (s *Service) releaseWrite(ctx context.Context, a Scope, repo string) (Repository, error) {
	r, err := s.authorizeRepo(ctx, a, repo, ActionRelease)
	if err != nil {
		return Repository{}, err
	}
	return r, r.writable()
}

func releaseFilter(perms EffectivePermissions, key string) ReleaseFilter {
	return ReleaseFilter{ID: key, IncludeDrafts: perms[ActionRelease], IncludePrivate: perms[ActionRead], Limit: 1}
}

func (s *Service) release(ctx context.Context, r Repository, f ReleaseFilter) (Release, error) {
	if !id.ValidGitRelease(f.ID) {
		return Release{}, Missing()
	}
	items, err := s.store.Releases(ctx, r, f)
	if err != nil {
		return Release{}, err
	}
	if len(items) == 0 {
		return Release{}, Missing()
	}
	return items[0], nil
}

func (s *Service) liveTags(ctx context.Context, r Repository) (map[string]string, error) {
	refs, err := s.host.Refs(ctx, r)
	if err != nil {
		return nil, hostError(err)
	}
	tags := make(map[string]string)
	for _, ref := range refs {
		if name, ok := strings.CutPrefix(ref.Name, "refs/tags/"); ok {
			tags[name] = ref.OID
		}
	}
	return tags, nil
}

func (s *Service) tagStates(ctx context.Context, r Repository, items []Release) {
	if len(items) == 0 {
		return
	}
	live, err := s.liveTags(ctx, r)
	for i, v := range items {
		switch {
		case err != nil:
			items[i].TagState = "unknown"
		case live[v.TagName] == "":
			items[i].TagState = "missing"
		case live[v.TagName] != v.TagOID:
			items[i].TagState = "drifted"
		default:
			items[i].TagState = "matched"
		}
	}
}

func validPage(limit, offset int32) error {
	if limit < 1 || limit > 100 || offset < 0 || offset > 1000000 {
		return apperr.InvalidArgument("INVALID_PAGE", "Invalid pagination.")
	}
	return nil
}

func (s *Service) listReleases(ctx context.Context, r Repository, perms EffectivePermissions, limit, offset int32) ([]Release, error) {
	if err := validPage(limit, offset); err != nil {
		return nil, err
	}
	f := releaseFilter(perms, "")
	f.Limit, f.Offset = limit, offset
	items, err := s.store.Releases(ctx, r, f)
	if err != nil {
		return nil, err
	}
	s.tagStates(ctx, r, items)
	return items, nil
}

// ListReleases includes drafts only for current release managers.
func (s *Service) ListReleases(ctx context.Context, a Scope, repo string, limit, offset int32) ([]Release, error) {
	r, perms, err := s.repoAccess(ctx, a, repo, ActionRead, false)
	if err != nil {
		return nil, err
	}
	if err = r.ready(); err != nil {
		return nil, err
	}
	return s.listReleases(ctx, r, perms, limit, offset)
}

// PublicListReleases excludes draft versions and internal files.
func (s *Service) PublicListReleases(ctx context.Context, ws, name string, limit, offset int32) ([]Release, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return nil, err
	}
	return s.listReleases(ctx, r, nil, limit, offset)
}

func (s *Service) getRelease(ctx context.Context, r Repository, perms EffectivePermissions, key string) (Release, error) {
	v, err := s.release(ctx, r, releaseFilter(perms, key))
	if err != nil {
		return Release{}, err
	}
	items := []Release{v}
	s.tagStates(ctx, r, items)
	return items[0], nil
}

// GetRelease reports drift without changing the pinned objects.
func (s *Service) GetRelease(ctx context.Context, a Scope, repo, key string) (Release, error) {
	r, perms, err := s.repoAccess(ctx, a, repo, ActionRead, false)
	if err != nil {
		return Release{}, err
	}
	if err = r.ready(); err != nil {
		return Release{}, err
	}
	return s.getRelease(ctx, r, perms, key)
}

// PublicGetRelease conceals unpublished versions even when the identifier is known.
func (s *Service) PublicGetRelease(ctx context.Context, ws, name, key string) (Release, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return Release{}, err
	}
	return s.getRelease(ctx, r, nil, key)
}

func (s *Service) pinTag(ctx context.Context, r Repository, a Scope, v *Release, target string) error {
	tags, err := s.liveTags(ctx, r)
	if err != nil {
		return err
	}
	if tags[v.TagName] == "" && target != "" {
		if err = s.CreateTag(ctx, a, r.ID, TagMutation{Name: v.TagName, TargetRef: target}); err != nil {
			return err
		}
		if tags, err = s.liveTags(ctx, r); err != nil {
			return err
		}
	}
	oid := tags[v.TagName]
	if oid == "" {
		return apperr.NotFound("REF_NOT_FOUND", "Release tag not found.")
	}
	// Resolve the exact tag namespace, including nested annotations and tags sharing a branch name.
	page, err := s.host.Commits(ctx, r, "refs/tags/"+v.TagName, CommitLogOptions{Limit: 1})
	if err != nil {
		return hostError(err)
	}
	current, err := s.liveTags(ctx, r)
	if err != nil {
		return err
	}
	if current[v.TagName] != oid || page.CommitOID == "" {
		return apperr.Conflict("REF_CHANGED", "Release tag changed. Reload and retry.")
	}
	v.TagOID, v.CommitOID = oid, page.CommitOID
	return nil
}

// CreateRelease defaults to a draft unless publication was explicitly requested.
func (s *Service) CreateRelease(ctx context.Context, a Scope, repo string, p ReleasePatch) (Release, error) {
	r, err := s.releaseWrite(ctx, a, repo)
	if err != nil {
		return Release{}, err
	}
	return s.saveRelease(ctx, r, a, Release{ID: id.NewGitRelease(), Draft: true}, p)
}

// HasPublicAttachments identifies drafts requiring distribution permission.
func (v Release) HasPublicAttachments() bool {
	return slices.ContainsFunc(v.Attachments, func(file Attachment) bool { return file.Public })
}

// UpdateRelease preserves pinned drafts across publication.
func (s *Service) UpdateRelease(ctx context.Context, a Scope, repo, key string, p ReleasePatch) (Release, error) {
	r, err := s.releaseWrite(ctx, a, repo)
	if err != nil {
		return Release{}, err
	}
	v, err := s.release(ctx, r, ReleaseFilter{ID: key, IncludeDrafts: true, IncludePrivate: true, Limit: 1})
	if err != nil {
		return Release{}, err
	}
	return s.saveRelease(ctx, r, a, v, p)
}

func (s *Service) saveRelease(ctx context.Context, r Repository, a Scope, v Release, p ReleasePatch) (Release, error) {
	wasDraft := v.Draft
	tag := ruleValue(p.TagName, v.TagName)
	v.Title = strings.TrimSpace(ruleValue(p.Title, v.Title))
	v.Body = ruleValue(p.Body, v.Body)
	v.Draft = ruleValue(p.Draft, v.Draft)
	v.Prerelease = ruleValue(p.Prerelease, v.Prerelease)
	if p == (ReleasePatch{}) || v.Title == "" || !validPullText(v.Title, 255) || !validPullText(tag, 255) || tag == "" || !validPullText(v.Body, 50000) {
		return Release{}, apperr.InvalidArgument("INVALID_RELEASE", "Invalid release fields.")
	}
	if !wasDraft && (v.Draft || tag != v.TagName || p.TargetRef != nil) {
		return Release{}, apperr.Conflict("RELEASE_PUBLISHED", "A published snapshot cannot be retargeted or unpublished.")
	}
	publish := wasDraft && !v.Draft
	if publish && v.HasPublicAttachments() {
		if _, err := s.authorizeRepo(ctx, a, r.ID, ActionPublish); err != nil {
			return Release{}, err
		}
	}
	if publish && v.TagOID != "" {
		// A publish request must never silently repin a reviewed draft or recreate a missing tag.
		tags, err := s.liveTags(ctx, r)
		if err != nil {
			return Release{}, err
		}
		if tags[v.TagName] == "" {
			return Release{}, apperr.Conflict("RELEASE_TAG_MISSING", "The pinned release tag is missing.")
		}
		if tag != v.TagName || tags[v.TagName] != v.TagOID {
			return Release{}, apperr.Conflict("RELEASE_TAG_DRIFTED", "Update the draft tag before publishing.")
		}
	} else if publish || tag != v.TagName || p.TargetRef != nil || p.TagName != nil && v.Draft {
		v.TagName = tag
		if err := s.pinTag(ctx, r, a, &v, ruleValue(p.TargetRef, "")); err != nil {
			return Release{}, err
		}
	}
	saved, err := s.store.SaveRelease(ctx, r, a.User.String(), v)
	if err != nil {
		return Release{}, err
	}
	if publish {
		s.emit(ctx, r, saved.ID, "release", "published", map[string]any{"releaseId": saved.ID, "tagName": saved.TagName, "tagOid": saved.TagOID, "commitOid": saved.CommitOID, "prerelease": saved.Prerelease})
	}
	items := []Release{saved}
	s.tagStates(ctx, r, items)
	return items[0], nil
}

// DeleteRelease removes all download grants before removing the underlying files.
func (s *Service) DeleteRelease(ctx context.Context, a Scope, repo, key string) error {
	r, err := s.releaseWrite(ctx, a, repo)
	if err != nil {
		return err
	}
	if !id.ValidGitRelease(key) {
		return Missing()
	}
	keys, err := s.store.DeleteRelease(ctx, r, a.User.String(), key)
	if err != nil {
		return err
	}
	// A disconnected client must not interrupt cleanup after metadata was removed.
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	var first error
	for _, file := range keys {
		if e := s.host.DeleteAttachment(finish, r, a.User, file); e != nil && first == nil {
			first = hostError(e)
		}
	}
	return first
}

// UploadAttachment publishes metadata only after the host verifies the complete stream.
func (s *Service) UploadAttachment(ctx context.Context, a Scope, repo, key string, file Attachment, body io.Reader) (Attachment, error) {
	r, err := s.releaseWrite(ctx, a, repo)
	if err != nil {
		return Attachment{}, err
	}
	if file.Public {
		if _, err = s.authorizeRepo(ctx, a, repo, ActionPublish); err != nil {
			return Attachment{}, err
		}
	}
	if !file.Valid() || body == nil || !validPullText(file.Filename, 255) || strings.TrimSpace(file.Filename) == "" || file.Filename == "." || file.Filename == ".." ||
		strings.ContainsAny(file.Filename, "/\\") || strings.IndexFunc(file.Filename, unicode.IsControl) >= 0 {
		return Attachment{}, apperr.InvalidArgument("INVALID_ATTACHMENT", "Invalid filename, size or SHA-256.")
	}
	parent, err := s.release(ctx, r, ReleaseFilter{ID: key, IncludeDrafts: true, Limit: 1})
	if err != nil {
		return Attachment{}, err
	}
	file.ID, file.ReleaseID = id.NewGitAttachment(), key
	got, err := s.host.PutAttachment(ctx, r, a.User, file.ID, file.AttachmentDigest, body)
	if err != nil {
		return Attachment{}, hostError(err)
	}
	var saved Attachment
	if got != file.AttachmentDigest {
		err = Offline(nil)
	} else {
		saved, err = s.store.AddAttachment(ctx, r, a.User.String(), file, parent.UpdatedAt)
	}
	if err == nil {
		return saved, nil
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	// A lost commit acknowledgement can leave a valid attachment. Never unlink an uncertain result.
	if saved.ID == "" {
		_ = s.host.DeleteAttachment(cleanup, r, a.User, file.ID)
	}
	return Attachment{}, err
}

// DeleteAttachment revokes access before unlinking one immutable object.
func (s *Service) DeleteAttachment(ctx context.Context, a Scope, repo, key, file string) error {
	r, err := s.releaseWrite(ctx, a, repo)
	if err != nil {
		return err
	}
	if !id.ValidGitRelease(key) || !id.ValidGitAttachment(file) {
		return Missing()
	}
	if err = s.store.RemoveAttachment(ctx, r, a.User.String(), key, file); err != nil {
		return err
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return hostError(s.host.DeleteAttachment(finish, r, a.User, file))
}

func (s *Service) download(ctx context.Context, r Repository, f ReleaseFilter, file string) (Attachment, io.ReadCloser, error) {
	if !id.ValidGitRelease(f.ID) || !id.ValidGitAttachment(file) {
		return Attachment{}, nil, Missing()
	}
	item, err := s.store.ReleaseAttachment(ctx, r, f, file)
	if err != nil {
		return Attachment{}, nil, err
	}
	stream, err := s.host.OpenAttachment(ctx, r, file)
	return item, stream, hostError(err)
}

// DownloadAttachment checks the release boundary even for a known file identifier.
func (s *Service) DownloadAttachment(ctx context.Context, a Scope, repo, key, file string) (Attachment, io.ReadCloser, error) {
	r, perms, err := s.repoAccess(ctx, a, repo, ActionRead, false)
	if err != nil {
		return Attachment{}, nil, err
	}
	if err = r.ready(); err != nil {
		return Attachment{}, nil, err
	}
	return s.download(ctx, r, releaseFilter(perms, key), file)
}

// PublicDownloadAttachment repeats public authorization on every new stream.
func (s *Service) PublicDownloadAttachment(ctx context.Context, ws, name, key, file string) (Attachment, io.ReadCloser, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return Attachment{}, nil, err
	}
	return s.download(ctx, r, releaseFilter(nil, key), file)
}
