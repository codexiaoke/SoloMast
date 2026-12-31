// Package pgstore implements PostgreSQL persistence for the logcenter domain.
package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/logcenter"
	"solomast/internal/logcenter/pgstore/dbgen"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// Store implements logcenter.Store backed by PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// New constructs a logcenter PostgreSQL store.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) q() *dbgen.Queries {
	return dbgen.New(s.pool)
}

// GetProjectBrief returns a lightweight workspace project projection.
func (s *Store) GetProjectBrief(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) (logcenter.ProjectBrief, error) {
	r, err := s.q().GetProjectBrief(ctx, dbgen.GetProjectBriefParams{
		WorkspaceID: workspaceID.String(),
		ID:          projectID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return logcenter.ProjectBrief{}, logcenter.ErrNotFound
		}
		return logcenter.ProjectBrief{}, fmt.Errorf("get project brief: %w", err)
	}
	return logcenter.ProjectBrief{ID: id.ProjectID(r.ID), Name: r.Name, Slug: r.Slug}, nil
}

// ListSources lists all structured log sources in a workspace.
func (s *Store) ListSources(ctx context.Context, workspaceID id.WorkspaceID) ([]logcenter.Source, error) {
	rows, err := s.q().ListSources(ctx, workspaceID.String())
	if err != nil {
		return nil, fmt.Errorf("list log sources: %w", err)
	}
	out := make([]logcenter.Source, 0, len(rows))
	for _, r := range rows {
		out = append(out, logcenter.Source{
			ID:              r.ID,
			WorkspaceID:     id.WorkspaceID(r.WorkspaceID),
			ProjectID:       id.ProjectID(r.ProjectID),
			ProjectName:     r.ProjectName,
			ProjectSlug:     r.ProjectSlug,
			Enabled:         r.Enabled,
			IngestKeyPrefix: r.IngestKeyPrefix,
			DailyLimit:      r.DailyLimit,
			RetentionDays:   r.RetentionDays,
			EventsToday:     r.EventsToday,
			DroppedToday:    r.DroppedToday,
			CreatedAt:       r.CreatedAt,
			UpdatedAt:       r.UpdatedAt,
		})
	}
	return out, nil
}

// GetSourceByProject fetches one project's log ingest source.
func (s *Store) GetSourceByProject(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) (logcenter.Source, error) {
	r, err := s.q().GetSourceByProject(ctx, dbgen.GetSourceByProjectParams{
		WorkspaceID: workspaceID.String(),
		ProjectID:   projectID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return logcenter.Source{}, logcenter.ErrNotFound
		}
		return logcenter.Source{}, fmt.Errorf("get log source: %w", err)
	}
	return logcenter.Source{
		ID:              r.ID,
		WorkspaceID:     id.WorkspaceID(r.WorkspaceID),
		ProjectID:       id.ProjectID(r.ProjectID),
		ProjectName:     r.ProjectName,
		ProjectSlug:     r.ProjectSlug,
		Enabled:         r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix,
		DailyLimit:      r.DailyLimit,
		RetentionDays:   r.RetentionDays,
		EventsToday:     r.EventsToday,
		DroppedToday:    r.DroppedToday,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}, nil
}

// GetSourceByKeyHash fetches a log source by SHA-256 hash of its ingest key.
func (s *Store) GetSourceByKeyHash(ctx context.Context, keyHash string) (logcenter.Source, error) {
	r, err := s.q().GetSourceByKeyHash(ctx, keyHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return logcenter.Source{}, logcenter.ErrNotFound
		}
		return logcenter.Source{}, fmt.Errorf("get log source by key: %w", err)
	}
	return logcenter.Source{
		ID:              r.ID,
		WorkspaceID:     id.WorkspaceID(r.WorkspaceID),
		ProjectID:       id.ProjectID(r.ProjectID),
		ProjectName:     r.ProjectName,
		ProjectSlug:     r.ProjectSlug,
		Enabled:         r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix,
		DailyLimit:      r.DailyLimit,
		RetentionDays:   r.RetentionDays,
		EventsToday:     r.EventsToday,
		DroppedToday:    r.DroppedToday,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}, nil
}

// UpsertSource creates a new log ingest source for a project.
func (s *Store) UpsertSource(ctx context.Context, src logcenter.Source, keyHash string) (logcenter.Source, error) {
	r, err := s.q().UpsertSource(ctx, dbgen.UpsertSourceParams{
		ID:              src.ID,
		WorkspaceID:     src.WorkspaceID.String(),
		ProjectID:       src.ProjectID.String(),
		Enabled:         src.Enabled,
		IngestKeyHash:   keyHash,
		IngestKeyPrefix: src.IngestKeyPrefix,
		DailyLimit:      src.DailyLimit,
		RetentionDays:   src.RetentionDays,
	})
	if err != nil {
		return logcenter.Source{}, fmt.Errorf("upsert log source: %w", err)
	}
	return logcenter.Source{
		ID:              r.ID,
		WorkspaceID:     id.WorkspaceID(r.WorkspaceID),
		ProjectID:       id.ProjectID(r.ProjectID),
		Enabled:         r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix,
		DailyLimit:      r.DailyLimit,
		RetentionDays:   r.RetentionDays,
		EventsToday:     r.EventsToday,
		DroppedToday:    r.DroppedToday,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}, nil
}

// UpdateSourceConfig updates mutable log source policy fields.
func (s *Store) UpdateSourceConfig(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, in logcenter.UpdateSourceInput) (logcenter.Source, error) {
	params := dbgen.UpdateSourceConfigParams{
		WorkspaceID: workspaceID.String(),
		ProjectID:   projectID.String(),
		Enabled:     in.Enabled,
	}
	if in.DailyLimit != nil {
		params.DailyLimit = pgtype.Int4{Int32: *in.DailyLimit, Valid: true}
	}
	if in.RetentionDays != nil {
		params.RetentionDays = pgtype.Int4{Int32: *in.RetentionDays, Valid: true}
	}
	r, err := s.q().UpdateSourceConfig(ctx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return logcenter.Source{}, logcenter.ErrNotFound
		}
		return logcenter.Source{}, fmt.Errorf("update log source: %w", err)
	}
	proj, _ := s.GetProjectBrief(ctx, workspaceID, projectID)
	return logcenter.Source{
		ID:              r.ID,
		WorkspaceID:     id.WorkspaceID(r.WorkspaceID),
		ProjectID:       id.ProjectID(r.ProjectID),
		ProjectName:     proj.Name,
		ProjectSlug:     proj.Slug,
		Enabled:         r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix,
		DailyLimit:      r.DailyLimit,
		RetentionDays:   r.RetentionDays,
		EventsToday:     r.EventsToday,
		DroppedToday:    r.DroppedToday,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}, nil
}

// RotateSourceKey swaps the hashed ingest key for a project log source.
func (s *Store) RotateSourceKey(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, keyHash, keyPrefix string) (logcenter.Source, error) {
	r, err := s.q().RotateSourceKey(ctx, dbgen.RotateSourceKeyParams{
		WorkspaceID:     workspaceID.String(),
		ProjectID:       projectID.String(),
		IngestKeyHash:   keyHash,
		IngestKeyPrefix: keyPrefix,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return logcenter.Source{}, logcenter.ErrNotFound
		}
		return logcenter.Source{}, fmt.Errorf("rotate log key: %w", err)
	}
	proj, _ := s.GetProjectBrief(ctx, workspaceID, projectID)
	return logcenter.Source{
		ID:              r.ID,
		WorkspaceID:     id.WorkspaceID(r.WorkspaceID),
		ProjectID:       id.ProjectID(r.ProjectID),
		ProjectName:     proj.Name,
		ProjectSlug:     proj.Slug,
		Enabled:         r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix,
		DailyLimit:      r.DailyLimit,
		RetentionDays:   r.RetentionDays,
		EventsToday:     r.EventsToday,
		DroppedToday:    r.DroppedToday,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}, nil
}

// InsertBatch writes accepted entries and updates daily counters atomically.
func (s *Store) InsertBatch(ctx context.Context, sourceID string, records []logcenter.EntryRecord, droppedCount int32) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		for _, rec := range records {
			if err := q.InsertEntry(ctx, dbgen.InsertEntryParams{
				ID:             rec.ID,
				WorkspaceID:    rec.WorkspaceID.String(),
				ProjectID:      rec.ProjectID.String(),
				SourceID:       rec.SourceID,
				Environment:    rec.Environment,
				Service:        rec.Service,
				Level:          string(rec.Level),
				Message:        rec.Message,
				TraceID:        rec.TraceID,
				ReleaseVersion: rec.ReleaseVersion,
				Attrs:          rec.AttrsJSON,
				Redacted:       rec.Redacted,
				OccurredAt:     rec.OccurredAt,
			}); err != nil {
				return fmt.Errorf("insert log entry: %w", err)
			}
		}
		if len(records) > 0 || droppedCount > 0 {
			if err := q.AddSourceCounters(ctx, dbgen.AddSourceCountersParams{
				ID:           sourceID,
				EventsToday:  int32(len(records)), //nolint:gosec // G115: len(records) <= 100
				DroppedToday: droppedCount,
			}); err != nil {
				return fmt.Errorf("update log source counters: %w", err)
			}
		}
		return nil
	})
}

// QueryLogs filters structured logs and returns severity counts for the active query.
func (s *Store) QueryLogs(ctx context.Context, workspaceID id.WorkspaceID, f logcenter.QueryFilter) (logcenter.QueryResult, error) {
	q := s.q()
	var projArg, levelArg, envArg, svcArg, traceArg, qArg *string
	if f.ProjectID != nil && !f.ProjectID.IsZero() {
		v := f.ProjectID.String()
		projArg = &v
	}
	if f.Level != "" {
		v := f.Level
		levelArg = &v
	}
	if f.Environment != "" {
		v := f.Environment
		envArg = &v
	}
	if f.Service != "" {
		v := f.Service
		svcArg = &v
	}
	if f.TraceID != "" {
		v := f.TraceID
		traceArg = &v
	}
	if f.Query != "" {
		v := f.Query
		qArg = &v
	}

	rows, err := q.QueryLogEntries(ctx, dbgen.QueryLogEntriesParams{
		WorkspaceID: workspaceID.String(),
		Limit:       int32(f.Limit),  //nolint:gosec // G115: bounded <= 200
		Offset:      int32(f.Offset), //nolint:gosec // G115: bounded pagination offset
		ProjectID:   projArg,
		Level:       levelArg,
		Environment: envArg,
		Service:     svcArg,
		TraceID:     traceArg,
		Query:       qArg,
	})
	if err != nil {
		return logcenter.QueryResult{}, fmt.Errorf("query log entries: %w", err)
	}
	cnt, err := q.CountLogEntries(ctx, dbgen.CountLogEntriesParams{
		WorkspaceID: workspaceID.String(),
		ProjectID:   projArg,
		Level:       levelArg,
		Environment: envArg,
		Service:     svcArg,
		TraceID:     traceArg,
		Query:       qArg,
	})
	if err != nil {
		return logcenter.QueryResult{}, fmt.Errorf("count log entries: %w", err)
	}

	items := make([]logcenter.Entry, 0, len(rows))
	for _, r := range rows {
		attrs := map[string]any{}
		if len(r.Attrs) > 0 {
			_ = json.Unmarshal(r.Attrs, &attrs)
		}
		items = append(items, logcenter.Entry{
			ID:             r.ID,
			WorkspaceID:    id.WorkspaceID(r.WorkspaceID),
			ProjectID:      id.ProjectID(r.ProjectID),
			ProjectName:    r.ProjectName,
			Environment:    r.Environment,
			Service:        r.Service,
			Level:          logcenter.Level(r.Level),
			Message:        r.Message,
			TraceID:        r.TraceID,
			ReleaseVersion: r.ReleaseVersion,
			Attrs:          attrs,
			Redacted:       r.Redacted,
			OccurredAt:     r.OccurredAt,
			ReceivedAt:     r.ReceivedAt,
		})
	}
	return logcenter.QueryResult{
		Items: items,
		Total: cnt.Total,
		Counts: logcenter.LevelCounts{
			Debug: cnt.DebugCount,
			Info:  cnt.InfoCount,
			Warn:  cnt.WarnCount,
			Error: cnt.ErrorCount,
			Fatal: cnt.FatalCount,
		},
		Limit:  f.Limit,
		Offset: f.Offset,
	}, nil
}
