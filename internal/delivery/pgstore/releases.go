package pgstore

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore/dbgen"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func release(row dbgen.DeliveryRelease) delivery.Release {
	return delivery.Release{ID: row.ID, TagName: row.TagName, TagOID: row.TagOid, CommitOID: row.CommitOid, Title: row.Title, Body: row.Body, Draft: row.Draft, Prerelease: row.Prerelease, PublishedAt: row.PublishedAt, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
}

func attachment(row dbgen.DeliveryReleaseAttachment) delivery.Attachment {
	return delivery.Attachment{ID: row.ID, ReleaseID: row.ReleaseID, Filename: row.Filename, ContentType: row.ContentType, Public: row.IsPublic, CreatedAt: row.CreatedAt, AttachmentDigest: delivery.AttachmentDigest{SizeBytes: row.SizeBytes, SHA256: row.Sha256}}
}

func attachFiles(ctx context.Context, q *dbgen.Queries, r delivery.Repository, items []delivery.Release, private bool) error {
	if len(items) == 0 {
		return nil
	}
	keys := make([]string, len(items))
	byID := make(map[string]*delivery.Release, len(items))
	for i := range items {
		keys[i] = items[i].ID
		byID[keys[i]] = &items[i]
	}
	files, err := q.ReleaseAttachments(ctx, dbgen.ReleaseAttachmentsParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ReleaseIds: keys, IncludePrivate: private})
	if err != nil {
		return err
	}
	for _, file := range files {
		v := byID[file.ReleaseID]
		v.Attachments = append(v.Attachments, attachment(file))
	}
	return nil
}

// Releases applies both visibility filters in SQL and batches file metadata for the page.
func (s *Store) Releases(ctx context.Context, r delivery.Repository, f delivery.ReleaseFilter) ([]delivery.Release, error) {
	rows, err := s.q.ListReleases(ctx, dbgen.ListReleasesParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, IncludeDrafts: f.IncludeDrafts, ReleaseID: f.ID, PageSize: f.Limit, PageOffset: f.Offset})
	if err != nil {
		return nil, err
	}
	items := make([]delivery.Release, len(rows))
	for i, row := range rows {
		items[i] = release(row)
	}
	return items, attachFiles(ctx, s.q, r, items, f.IncludePrivate)
}

// ReleaseAttachment checks the whole download boundary in one indexed lookup.
func (s *Store) ReleaseAttachment(ctx context.Context, r delivery.Repository, f delivery.ReleaseFilter, key string) (delivery.Attachment, error) {
	row, err := s.q.ReleaseAttachment(ctx, dbgen.ReleaseAttachmentParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ReleaseID: f.ID, ID: key, RepoName: r.Name, IncludeDrafts: f.IncludeDrafts, IncludePrivate: f.IncludePrivate})
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.Attachment{}, delivery.Missing()
	}
	return attachment(row), err
}

func (s *Store) releaseMutation(ctx context.Context, r delivery.Repository, actor, action, key, file string, publish bool, apply func(*dbgen.Queries) error, events ...*delivery.WebhookEvent) error {
	info := map[string]any{"releaseId": key}
	if file != "" {
		info["attachmentId"] = file
	}
	return s.mutate(ctx, r, actor, id.NewOperation().String(), action, info, func(q *dbgen.Queries) (int64, error) {
		// Host I/O may outlive a policy change. Reauthorize under the repository lock.
		actions := []delivery.RepositoryAction{delivery.ActionRelease}
		if publish {
			actions = append(actions, delivery.ActionPublish)
		}
		if err := lockAuthorized(ctx, q, r, actor, false, actions...); err != nil {
			return 0, err
		}
		err := apply(q)
		if err == nil && file != "" {
			// Invalidate concurrent publication based on a different attachment list.
			err = q.TouchRelease(ctx, dbgen.TouchReleaseParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: key})
		}
		if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.Code == "23505" {
			return 0, apperr.Conflict("RELEASE_CONFLICT", "The release tag or attachment filename already exists.")
		}
		return 1, err
	}, events...)
}

// SaveRelease compares the version read before resolving Git refs to prevent stale publication.
func (s *Store) SaveRelease(ctx context.Context, r delivery.Repository, actor string, v delivery.Release) (delivery.Release, error) {
	action := "git.release.update"
	if v.CreatedAt.IsZero() {
		action = "git.release.create"
	}
	if !v.Draft && v.PublishedAt == nil {
		action = "git.release.publish"
	}
	var event delivery.WebhookEvent
	if action == "git.release.publish" {
		event = delivery.WebhookEvent{ID: v.ID, RepositoryID: r.ID, Type: "release", Action: "published", Data: map[string]any{"releaseId": v.ID, "tagName": v.TagName, "tagOid": v.TagOID, "commitOid": v.CommitOID, "prerelease": v.Prerelease}}
	}
	var items [1]delivery.Release
	err := s.releaseMutation(ctx, r, actor, action, v.ID, "", action == "git.release.publish" && v.HasPublicAttachments(), func(q *dbgen.Queries) error {
		var row dbgen.DeliveryRelease
		var err error
		if v.CreatedAt.IsZero() {
			row, err = q.InsertRelease(ctx, dbgen.InsertReleaseParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: v.ID, TagName: v.TagName, TagOid: v.TagOID, CommitOid: v.CommitOID, Title: v.Title, Body: v.Body, Draft: v.Draft, Prerelease: v.Prerelease, CreatedBy: actor})
		} else {
			row, err = q.UpdateRelease(ctx, dbgen.UpdateReleaseParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: v.ID, TagName: v.TagName, TagOid: v.TagOID, CommitOid: v.CommitOID, Title: v.Title, Body: v.Body, Draft: v.Draft, Prerelease: v.Prerelease, UpdatedAt: v.UpdatedAt})
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.Conflict("RELEASE_CHANGED", "Release changed. Reload and retry.")
			}
		}
		if err != nil {
			return err
		}
		items[0] = release(row)
		return attachFiles(ctx, q, r, items[:], true)
	}, &event)
	return items[0], err
}

// DeleteRelease enumerates cleanup targets under the same lock as cascading deletion.
func (s *Store) DeleteRelease(ctx context.Context, r delivery.Repository, actor, key string) ([]string, error) {
	var keys []string
	err := s.releaseMutation(ctx, r, actor, "git.release.delete", key, "", false, func(q *dbgen.Queries) error {
		files, err := q.ReleaseAttachments(ctx, dbgen.ReleaseAttachmentsParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ReleaseIds: []string{key}, IncludePrivate: true})
		if err != nil {
			return err
		}
		for _, f := range files {
			keys = append(keys, f.ID)
		}
		_, err = q.DeleteRelease(ctx, dbgen.DeleteReleaseParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: key})
		return err
	})
	return keys, err
}

// AddAttachment requires the parent release to still exist after streaming.
func (s *Store) AddAttachment(ctx context.Context, r delivery.Repository, actor string, v delivery.Attachment, releaseUpdatedAt time.Time) (delivery.Attachment, error) {
	var row dbgen.DeliveryReleaseAttachment
	err := s.releaseMutation(ctx, r, actor, "git.attachment.upload", v.ReleaseID, v.ID, v.Public, func(q *dbgen.Queries) error {
		var err error
		row, err = q.InsertReleaseAttachment(ctx, dbgen.InsertReleaseAttachmentParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: v.ID, ReleaseID: v.ReleaseID, ReleaseUpdatedAt: releaseUpdatedAt, Filename: v.Filename, SizeBytes: v.SizeBytes, Sha256: v.SHA256, IsPublic: v.Public, UploadedBy: actor})
		// A draft might have been published during the upload. Never publish an unreviewed file.
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Conflict("RELEASE_CHANGED", "Release changed during upload. Reload and retry.")
		}
		return err
	})
	return attachment(row), err
}

// RemoveAttachment scopes the revocation to one release and repository.
func (s *Store) RemoveAttachment(ctx context.Context, r delivery.Repository, actor, key, file string) error {
	return s.releaseMutation(ctx, r, actor, "git.attachment.delete", key, file, false, func(q *dbgen.Queries) error {
		_, err := q.DeleteReleaseAttachment(ctx, dbgen.DeleteReleaseAttachmentParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ReleaseID: key, ID: file})
		return err
	})
}
