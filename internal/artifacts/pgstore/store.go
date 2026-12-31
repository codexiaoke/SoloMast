// Package pgstore implements artifacts.Store backed by PostgreSQL 17 and sqlc.
package pgstore

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/access"
	"solomast/internal/artifacts"
	"solomast/internal/artifacts/pgstore/dbgen"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

const (
	pgUniqueViolationCode     = "23505"
	pgForeignKeyViolationCode = "23503"
)

// AuditWriter inserts an access audit log entry inside an active pgx transaction.
type AuditWriter func(ctx context.Context, tx pgx.Tx, entry access.AuditEntry) error

// Store implements artifacts.Store.
type Store struct {
	pool  *pgxpool.Pool
	audit AuditWriter
	txStore
}

// New constructs a PostgreSQL-backed artifacts Store.
func New(pool *pgxpool.Pool, audit AuditWriter) *Store {
	return &Store{
		pool:    pool,
		audit:   audit,
		txStore: txStore{q: dbgen.New(pool), audit: audit},
	}
}

// InTx executes fn inside a short PostgreSQL transaction.
func (s *Store) InTx(ctx context.Context, fn func(artifacts.Tx) error) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(&txStore{q: s.q.WithTx(tx), tx: tx, audit: s.audit})
	})
}

type txStore struct {
	q     *dbgen.Queries
	tx    pgx.Tx
	audit AuditWriter
}

func isUnique(err error) bool {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.Code == pgUniqueViolationCode
	}
	return false
}

func isFK(err error) bool {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.Code == pgForeignKeyViolationCode
	}
	return false
}

func (s *txStore) CreateApp(ctx context.Context, app artifacts.App) (artifacts.App, error) {
	r, err := s.q.CreateApp(ctx, dbgen.CreateAppParams{
		ID:             app.ID,
		WorkspaceID:    app.WorkspaceID.String(),
		ProjectID:      app.ProjectID.String(),
		Slug:           app.Slug,
		Name:           app.Name,
		Summary:        app.Summary,
		PublicEnabled:  app.PublicEnabled,
		DefaultChannel: string(app.DefaultChannel),
		MinVersion:     app.MinVersion,
		CreatedBy:      app.CreatedBy.String(),
	})
	if err != nil {
		if isUnique(err) {
			return artifacts.App{}, artifacts.ErrAlreadyExists
		}
		if isFK(err) {
			return artifacts.App{}, artifacts.ErrNotFound
		}
		return artifacts.App{}, err
	}
	return toAppFromTable(r), nil
}

func (s *txStore) GetApp(ctx context.Context, workspaceID id.WorkspaceID, appID string) (artifacts.App, error) {
	r, err := s.q.GetApp(ctx, dbgen.GetAppParams{
		WorkspaceID: workspaceID.String(),
		ID:          appID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return artifacts.App{}, artifacts.ErrNotFound
		}
		return artifacts.App{}, err
	}
	return artifacts.App{
		ID:             r.ID,
		WorkspaceID:    id.WorkspaceID(r.WorkspaceID),
		ProjectID:      id.ProjectID(r.ProjectID),
		Slug:           r.Slug,
		Name:           r.Name,
		Summary:        r.Summary,
		PublicEnabled:  r.PublicEnabled,
		DefaultChannel: artifacts.Channel(r.DefaultChannel),
		MinVersion:     r.MinVersion,
		ReleaseCount:   r.ReleaseCount,
		TotalDownloads: r.TotalDownloads,
		LatestVersion:  r.LatestVersion,
		CreatedBy:      id.UserID(r.CreatedBy),
		CreatedAt:      r.CreatedAt,
		UpdatedAt:      r.UpdatedAt,
	}, nil
}

func (s *txStore) GetPublicAppBySlug(ctx context.Context, slug string) (artifacts.App, error) {
	r, err := s.q.GetPublicAppBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return artifacts.App{}, artifacts.ErrNotFound
		}
		return artifacts.App{}, err
	}
	return artifacts.App{
		ID:             r.ID,
		WorkspaceID:    id.WorkspaceID(r.WorkspaceID),
		ProjectID:      id.ProjectID(r.ProjectID),
		Slug:           r.Slug,
		Name:           r.Name,
		Summary:        r.Summary,
		PublicEnabled:  r.PublicEnabled,
		DefaultChannel: artifacts.Channel(r.DefaultChannel),
		MinVersion:     r.MinVersion,
		ReleaseCount:   r.ReleaseCount,
		TotalDownloads: r.TotalDownloads,
		LatestVersion:  r.LatestVersion,
		CreatedBy:      id.UserID(r.CreatedBy),
		CreatedAt:      r.CreatedAt,
		UpdatedAt:      r.UpdatedAt,
	}, nil
}

func (s *txStore) ListApps(ctx context.Context, workspaceID id.WorkspaceID) ([]artifacts.App, error) {
	rows, err := s.q.ListApps(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]artifacts.App, len(rows))
	for i, r := range rows {
		out[i] = artifacts.App{
			ID:             r.ID,
			WorkspaceID:    id.WorkspaceID(r.WorkspaceID),
			ProjectID:      id.ProjectID(r.ProjectID),
			Slug:           r.Slug,
			Name:           r.Name,
			Summary:        r.Summary,
			PublicEnabled:  r.PublicEnabled,
			DefaultChannel: artifacts.Channel(r.DefaultChannel),
			MinVersion:     r.MinVersion,
			ReleaseCount:   r.ReleaseCount,
			TotalDownloads: r.TotalDownloads,
			LatestVersion:  r.LatestVersion,
			CreatedBy:      id.UserID(r.CreatedBy),
			CreatedAt:      r.CreatedAt,
			UpdatedAt:      r.UpdatedAt,
		}
	}
	return out, nil
}

func (s *txStore) UpdateApp(ctx context.Context, app artifacts.App) (artifacts.App, error) {
	r, err := s.q.UpdateApp(ctx, dbgen.UpdateAppParams{
		WorkspaceID:    app.WorkspaceID.String(),
		ID:             app.ID,
		Name:           app.Name,
		Summary:        app.Summary,
		PublicEnabled:  app.PublicEnabled,
		DefaultChannel: string(app.DefaultChannel),
		MinVersion:     app.MinVersion,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return artifacts.App{}, artifacts.ErrNotFound
		}
		return artifacts.App{}, err
	}
	out := toAppFromTable(r)
	out.ReleaseCount = app.ReleaseCount
	out.TotalDownloads = app.TotalDownloads
	out.LatestVersion = app.LatestVersion
	return out, nil
}

func (s *txStore) DeleteApp(ctx context.Context, workspaceID id.WorkspaceID, appID string) (bool, error) {
	n, err := s.q.DeleteApp(ctx, dbgen.DeleteAppParams{
		WorkspaceID: workspaceID.String(),
		ID:          appID,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) CreateRelease(ctx context.Context, rel artifacts.Release) (artifacts.Release, error) {
	r, err := s.q.CreateRelease(ctx, dbgen.CreateReleaseParams{
		ID:                  rel.ID,
		WorkspaceID:         rel.WorkspaceID.String(),
		AppID:               rel.AppID,
		Version:             rel.Version,
		Channel:             string(rel.Channel),
		Status:              string(rel.Status),
		RolloutPercent:      int32(rel.RolloutPercent), //nolint:gosec // G115: validated 0..100
		Mandatory:           rel.Mandatory,
		MinSupportedVersion: rel.MinSupportedVersion,
		ReleaseNotes:        rel.ReleaseNotes,
		CreatedBy:           rel.CreatedBy.String(),
	})
	if err != nil {
		if isUnique(err) {
			return artifacts.Release{}, artifacts.ErrAlreadyExists
		}
		if isFK(err) {
			return artifacts.Release{}, artifacts.ErrNotFound
		}
		return artifacts.Release{}, err
	}
	return toRelease(r), nil
}

func (s *txStore) GetRelease(ctx context.Context, workspaceID id.WorkspaceID, appID, releaseID string) (artifacts.Release, error) {
	r, err := s.q.GetRelease(ctx, dbgen.GetReleaseParams{
		WorkspaceID: workspaceID.String(),
		AppID:       appID,
		ID:          releaseID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return artifacts.Release{}, artifacts.ErrNotFound
		}
		return artifacts.Release{}, err
	}
	return toRelease(r), nil
}

func (s *txStore) ListReleases(ctx context.Context, workspaceID id.WorkspaceID, appID string) ([]artifacts.Release, error) {
	rows, err := s.q.ListReleases(ctx, dbgen.ListReleasesParams{
		WorkspaceID: workspaceID.String(),
		AppID:       appID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]artifacts.Release, len(rows))
	for i, r := range rows {
		out[i] = toRelease(r)
	}
	return out, nil
}

func (s *txStore) ListPublishedReleases(ctx context.Context, workspaceID id.WorkspaceID, appID string) ([]artifacts.Release, error) {
	rows, err := s.q.ListPublishedReleases(ctx, dbgen.ListPublishedReleasesParams{
		WorkspaceID: workspaceID.String(),
		AppID:       appID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]artifacts.Release, len(rows))
	for i, r := range rows {
		out[i] = toRelease(r)
	}
	return out, nil
}

func (s *txStore) UpdateRelease(ctx context.Context, rel artifacts.Release) (artifacts.Release, error) {
	r, err := s.q.UpdateRelease(ctx, dbgen.UpdateReleaseParams{
		WorkspaceID:         rel.WorkspaceID.String(),
		AppID:               rel.AppID,
		ID:                  rel.ID,
		Status:              string(rel.Status),
		RolloutPercent:      int32(rel.RolloutPercent), //nolint:gosec // G115: validated 0..100
		Mandatory:           rel.Mandatory,
		MinSupportedVersion: rel.MinSupportedVersion,
		ReleaseNotes:        rel.ReleaseNotes,
		PauseReason:         rel.PauseReason,
		PublishedAt:         rel.PublishedAt,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return artifacts.Release{}, artifacts.ErrNotFound
		}
		return artifacts.Release{}, err
	}
	return toRelease(r), nil
}

func (s *txStore) DeleteRelease(ctx context.Context, workspaceID id.WorkspaceID, appID, releaseID string) (bool, error) {
	n, err := s.q.DeleteRelease(ctx, dbgen.DeleteReleaseParams{
		WorkspaceID: workspaceID.String(),
		AppID:       appID,
		ID:          releaseID,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) CreateFile(ctx context.Context, f artifacts.File) (artifacts.File, error) {
	r, err := s.q.CreateFile(ctx, dbgen.CreateFileParams{
		ID:             f.ID,
		WorkspaceID:    f.WorkspaceID.String(),
		AppID:          f.AppID,
		ReleaseID:      f.ReleaseID,
		Filename:       f.Filename,
		Platform:       string(f.Platform),
		Arch:           string(f.Arch),
		ContentType:    f.ContentType,
		SizeBytes:      f.SizeBytes,
		Sha256:         f.SHA256,
		StorageRelPath: f.StorageRelPath,
		CreatedBy:      f.CreatedBy.String(),
	})
	if err != nil {
		if isUnique(err) {
			return artifacts.File{}, artifacts.ErrAlreadyExists
		}
		if isFK(err) {
			return artifacts.File{}, artifacts.ErrNotFound
		}
		return artifacts.File{}, err
	}
	return toFile(r), nil
}

func (s *txStore) GetFile(ctx context.Context, workspaceID id.WorkspaceID, appID, fileID string) (artifacts.File, error) {
	r, err := s.q.GetFile(ctx, dbgen.GetFileParams{
		WorkspaceID: workspaceID.String(),
		AppID:       appID,
		ID:          fileID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return artifacts.File{}, artifacts.ErrNotFound
		}
		return artifacts.File{}, err
	}
	return toFile(r), nil
}

func (s *txStore) ListFilesForApp(ctx context.Context, workspaceID id.WorkspaceID, appID string) ([]artifacts.File, error) {
	rows, err := s.q.ListFilesForApp(ctx, dbgen.ListFilesForAppParams{
		WorkspaceID: workspaceID.String(),
		AppID:       appID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]artifacts.File, len(rows))
	for i, r := range rows {
		out[i] = toFile(r)
	}
	return out, nil
}

func (s *txStore) DeleteFile(ctx context.Context, workspaceID id.WorkspaceID, appID, releaseID, fileID string) (artifacts.File, error) {
	r, err := s.q.DeleteFile(ctx, dbgen.DeleteFileParams{
		WorkspaceID: workspaceID.String(),
		AppID:       appID,
		ReleaseID:   releaseID,
		ID:          fileID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return artifacts.File{}, artifacts.ErrNotFound
		}
		return artifacts.File{}, err
	}
	return toFile(r), nil
}

func (s *txStore) IncrementFileDownloadCount(ctx context.Context, workspaceID id.WorkspaceID, fileID string) error {
	return s.q.IncrementFileDownloadCount(ctx, dbgen.IncrementFileDownloadCountParams{
		WorkspaceID: workspaceID.String(),
		ID:          fileID,
	})
}

func (s *txStore) RecordAudit(ctx context.Context, rec artifacts.AuditRecord) error {
	if s.audit == nil || s.tx == nil {
		return nil
	}
	return s.audit(ctx, s.tx, access.AuditEntry{
		ID:          rec.ID,
		WorkspaceID: rec.WorkspaceID,
		ActorID:     rec.ActorID,
		Action:      rec.Action,
		TargetType:  rec.TargetType,
		TargetID:    rec.TargetID,
		Result:      access.AuditResult(rec.Result),
		IPAddr:      rec.IPAddr,
		Details:     rec.Details,
	})
}

func toAppFromTable(r dbgen.ArtifactsApp) artifacts.App {
	return artifacts.App{
		ID:             r.ID,
		WorkspaceID:    id.WorkspaceID(r.WorkspaceID),
		ProjectID:      id.ProjectID(r.ProjectID),
		Slug:           r.Slug,
		Name:           r.Name,
		Summary:        r.Summary,
		PublicEnabled:  r.PublicEnabled,
		DefaultChannel: artifacts.Channel(r.DefaultChannel),
		MinVersion:     r.MinVersion,
		CreatedBy:      id.UserID(r.CreatedBy),
		CreatedAt:      r.CreatedAt,
		UpdatedAt:      r.UpdatedAt,
	}
}

func toRelease(r dbgen.ArtifactsRelease) artifacts.Release {
	return artifacts.Release{
		ID:                  r.ID,
		WorkspaceID:         id.WorkspaceID(r.WorkspaceID),
		AppID:               r.AppID,
		Version:             r.Version,
		Channel:             artifacts.Channel(r.Channel),
		Status:              artifacts.ReleaseStatus(r.Status),
		RolloutPercent:      int(r.RolloutPercent),
		Mandatory:           r.Mandatory,
		MinSupportedVersion: r.MinSupportedVersion,
		ReleaseNotes:        r.ReleaseNotes,
		PauseReason:         r.PauseReason,
		PublishedAt:         r.PublishedAt,
		Files:               []artifacts.File{},
		CreatedBy:           id.UserID(r.CreatedBy),
		CreatedAt:           r.CreatedAt,
		UpdatedAt:           r.UpdatedAt,
	}
}

func toFile(r dbgen.ArtifactsFile) artifacts.File {
	return artifacts.File{
		ID:             r.ID,
		WorkspaceID:    id.WorkspaceID(r.WorkspaceID),
		AppID:          r.AppID,
		ReleaseID:      r.ReleaseID,
		Filename:       r.Filename,
		Platform:       artifacts.Platform(r.Platform),
		Arch:           artifacts.Arch(r.Arch),
		ContentType:    r.ContentType,
		SizeBytes:      r.SizeBytes,
		SHA256:         r.Sha256,
		StorageRelPath: r.StorageRelPath,
		DownloadCount:  r.DownloadCount,
		CreatedBy:      id.UserID(r.CreatedBy),
		CreatedAt:      r.CreatedAt,
	}
}
