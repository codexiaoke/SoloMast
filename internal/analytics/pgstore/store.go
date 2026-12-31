// Package pgstore implements PostgreSQL persistence for the analytics domain.
package pgstore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/analytics"
	"solomast/internal/analytics/pgstore/dbgen"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// Store implements analytics.Store backed by PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// New constructs an analytics PostgreSQL store.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) q() *dbgen.Queries {
	return dbgen.New(s.pool)
}

// ListWorkspaceProjects returns lightweight project projections in a workspace.
func (s *Store) ListWorkspaceProjects(ctx context.Context, workspaceID id.WorkspaceID) ([]analytics.ProjectBrief, error) {
	rows, err := s.q().ListWorkspaceProjects(ctx, workspaceID.String())
	if err != nil {
		return nil, fmt.Errorf("list workspace projects: %w", err)
	}
	out := make([]analytics.ProjectBrief, 0, len(rows))
	for _, r := range rows {
		out = append(out, analytics.ProjectBrief{
			ID:   id.ProjectID(r.ID),
			Name: r.Name,
			Slug: r.Slug,
		})
	}
	return out, nil
}

// GetProjectBrief returns one workspace project projection.
func (s *Store) GetProjectBrief(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) (analytics.ProjectBrief, error) {
	row, err := s.q().GetProjectBrief(ctx, dbgen.GetProjectBriefParams{
		WorkspaceID: workspaceID.String(),
		ID:          projectID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return analytics.ProjectBrief{}, analytics.ErrNotFound
		}
		return analytics.ProjectBrief{}, fmt.Errorf("get project brief: %w", err)
	}
	return analytics.ProjectBrief{ID: id.ProjectID(row.ID), Name: row.Name, Slug: row.Slug}, nil
}

// ListSources lists all telemetry sources in a workspace.
func (s *Store) ListSources(ctx context.Context, workspaceID id.WorkspaceID) ([]analytics.Source, error) {
	rows, err := s.q().ListSources(ctx, workspaceID.String())
	if err != nil {
		return nil, fmt.Errorf("list analytics sources: %w", err)
	}
	out := make([]analytics.Source, 0, len(rows))
	for _, r := range rows {
		out = append(out, analytics.Source{
			ID:              r.ID,
			WorkspaceID:     id.WorkspaceID(r.WorkspaceID),
			ProjectID:       id.ProjectID(r.ProjectID),
			ProjectName:     r.ProjectName,
			ProjectSlug:     r.ProjectSlug,
			Enabled:         r.Enabled,
			IngestKeyPrefix: r.IngestKeyPrefix,
			DailyLimit:      r.DailyLimit,
			RetentionDays:   r.RetentionDays,
			AllowedOrigins:  nonNilStrings(r.AllowedOrigins),
			EventsToday:     r.EventsToday,
			DroppedToday:    r.DroppedToday,
			CreatedAt:       r.CreatedAt,
			UpdatedAt:       r.UpdatedAt,
		})
	}
	return out, nil
}

// GetSourceByProject fetches a project's telemetry source.
func (s *Store) GetSourceByProject(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) (analytics.Source, error) {
	r, err := s.q().GetSourceByProject(ctx, dbgen.GetSourceByProjectParams{
		WorkspaceID: workspaceID.String(),
		ProjectID:   projectID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return analytics.Source{}, analytics.ErrNotFound
		}
		return analytics.Source{}, fmt.Errorf("get analytics source: %w", err)
	}
	return analytics.Source{
		ID:              r.ID,
		WorkspaceID:     id.WorkspaceID(r.WorkspaceID),
		ProjectID:       id.ProjectID(r.ProjectID),
		ProjectName:     r.ProjectName,
		ProjectSlug:     r.ProjectSlug,
		Enabled:         r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix,
		DailyLimit:      r.DailyLimit,
		RetentionDays:   r.RetentionDays,
		AllowedOrigins:  nonNilStrings(r.AllowedOrigins),
		EventsToday:     r.EventsToday,
		DroppedToday:    r.DroppedToday,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}, nil
}

// GetSourceByKeyHash fetches a telemetry source by SHA-256 key hash.
func (s *Store) GetSourceByKeyHash(ctx context.Context, keyHash string) (analytics.Source, error) {
	r, err := s.q().GetSourceByKeyHash(ctx, keyHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return analytics.Source{}, analytics.ErrNotFound
		}
		return analytics.Source{}, fmt.Errorf("get analytics source by key: %w", err)
	}
	return analytics.Source{
		ID:              r.ID,
		WorkspaceID:     id.WorkspaceID(r.WorkspaceID),
		ProjectID:       id.ProjectID(r.ProjectID),
		ProjectName:     r.ProjectName,
		ProjectSlug:     r.ProjectSlug,
		Enabled:         r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix,
		DailyLimit:      r.DailyLimit,
		RetentionDays:   r.RetentionDays,
		AllowedOrigins:  nonNilStrings(r.AllowedOrigins),
		EventsToday:     r.EventsToday,
		DroppedToday:    r.DroppedToday,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}, nil
}

// UpsertSource creates a telemetry source or touches an existing one.
func (s *Store) UpsertSource(ctx context.Context, src analytics.Source, keyHash string) (analytics.Source, error) {
	r, err := s.q().UpsertSource(ctx, dbgen.UpsertSourceParams{
		ID:              src.ID,
		WorkspaceID:     src.WorkspaceID.String(),
		ProjectID:       src.ProjectID.String(),
		Enabled:         src.Enabled,
		IngestKeyHash:   keyHash,
		IngestKeyPrefix: src.IngestKeyPrefix,
		DailyLimit:      src.DailyLimit,
		RetentionDays:   src.RetentionDays,
		AllowedOrigins:  nonNilStrings(src.AllowedOrigins),
	})
	if err != nil {
		return analytics.Source{}, fmt.Errorf("upsert analytics source: %w", err)
	}
	return analytics.Source{
		ID:              r.ID,
		WorkspaceID:     id.WorkspaceID(r.WorkspaceID),
		ProjectID:       id.ProjectID(r.ProjectID),
		Enabled:         r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix,
		DailyLimit:      r.DailyLimit,
		RetentionDays:   r.RetentionDays,
		AllowedOrigins:  nonNilStrings(r.AllowedOrigins),
		EventsToday:     r.EventsToday,
		DroppedToday:    r.DroppedToday,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}, nil
}

// UpdateSourceConfig updates mutable source policy fields.
func (s *Store) UpdateSourceConfig(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, in analytics.UpdateSourceInput) (analytics.Source, error) {
	params := dbgen.UpdateSourceConfigParams{
		WorkspaceID: workspaceID.String(),
		ProjectID:   projectID.String(),
	}
	if in.Enabled != nil {
		params.Enabled = in.Enabled
	}
	if in.DailyLimit != nil {
		params.DailyLimit = pgtype.Int4{Int32: *in.DailyLimit, Valid: true}
	}
	if in.RetentionDays != nil {
		params.RetentionDays = pgtype.Int4{Int32: *in.RetentionDays, Valid: true}
	}
	if in.AllowedOrigins != nil {
		params.AllowedOrigins = in.AllowedOrigins
	}
	r, err := s.q().UpdateSourceConfig(ctx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return analytics.Source{}, analytics.ErrNotFound
		}
		return analytics.Source{}, fmt.Errorf("update analytics source config: %w", err)
	}
	proj, _ := s.GetProjectBrief(ctx, workspaceID, projectID)
	return analytics.Source{
		ID:              r.ID,
		WorkspaceID:     id.WorkspaceID(r.WorkspaceID),
		ProjectID:       id.ProjectID(r.ProjectID),
		ProjectName:     proj.Name,
		ProjectSlug:     proj.Slug,
		Enabled:         r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix,
		DailyLimit:      r.DailyLimit,
		RetentionDays:   r.RetentionDays,
		AllowedOrigins:  nonNilStrings(r.AllowedOrigins),
		EventsToday:     r.EventsToday,
		DroppedToday:    r.DroppedToday,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}, nil
}

// RotateSourceKey swaps the hashed ingest key for a project.
func (s *Store) RotateSourceKey(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, keyHash, keyPrefix string) (analytics.Source, error) {
	r, err := s.q().RotateSourceKey(ctx, dbgen.RotateSourceKeyParams{
		WorkspaceID:     workspaceID.String(),
		ProjectID:       projectID.String(),
		IngestKeyHash:   keyHash,
		IngestKeyPrefix: keyPrefix,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return analytics.Source{}, analytics.ErrNotFound
		}
		return analytics.Source{}, fmt.Errorf("rotate analytics key: %w", err)
	}
	proj, _ := s.GetProjectBrief(ctx, workspaceID, projectID)
	return analytics.Source{
		ID:              r.ID,
		WorkspaceID:     id.WorkspaceID(r.WorkspaceID),
		ProjectID:       id.ProjectID(r.ProjectID),
		ProjectName:     proj.Name,
		ProjectSlug:     proj.Slug,
		Enabled:         r.Enabled,
		IngestKeyPrefix: r.IngestKeyPrefix,
		DailyLimit:      r.DailyLimit,
		RetentionDays:   r.RetentionDays,
		AllowedOrigins:  nonNilStrings(r.AllowedOrigins),
		EventsToday:     r.EventsToday,
		DroppedToday:    r.DroppedToday,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}, nil
}

// RecordDropped increments the daily dropped counter for a quota-limited source.
func (s *Store) RecordDropped(ctx context.Context, sourceID string, _ time.Time) error {
	return s.q().IncrementSourceDropped(ctx, sourceID)
}

// InsertEvent stores a telemetry event and increments the source's daily counter in one transaction.
func (s *Store) InsertEvent(ctx context.Context, ev analytics.EventRecord, _ time.Time) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.InsertEvent(ctx, dbgen.InsertEventParams{
			ID:             ev.ID,
			WorkspaceID:    ev.WorkspaceID.String(),
			ProjectID:      ev.ProjectID.String(),
			SourceID:       ev.SourceID,
			EventName:      ev.EventName,
			DistinctHash:   ev.DistinctHash,
			SessionHash:    ev.SessionHash,
			ReleaseVersion: ev.ReleaseVersion,
			Channel:        ev.Channel,
			Platform:       string(ev.Platform),
			OsVersion:      ev.OSVersion,
			Path:           ev.Path,
			Props:          ev.PropsJSON,
			OccurredAt:     ev.OccurredAt,
		}); err != nil {
			return fmt.Errorf("insert telemetry event: %w", err)
		}
		if err := q.IncrementSourceEvents(ctx, ev.SourceID); err != nil {
			return fmt.Errorf("increment source events: %w", err)
		}
		return nil
	})
}

// QueryWorkspaceStats aggregates DAU/WAU/event totals across a workspace and by project.
func (s *Store) QueryWorkspaceStats(ctx context.Context, workspaceID id.WorkspaceID, since, daySince, weekSince time.Time) (analytics.WorkspaceStats, error) {
	totals, err := s.q().QueryWorkspaceTotals(ctx, dbgen.QueryWorkspaceTotalsParams{
		WorkspaceID:  workspaceID.String(),
		OccurredAt:   since,
		OccurredAt_2: daySince,
		OccurredAt_3: weekSince,
	})
	if err != nil {
		return analytics.WorkspaceStats{}, fmt.Errorf("query workspace totals: %w", err)
	}
	byProjRows, err := s.q().QueryWorkspaceByProject(ctx, dbgen.QueryWorkspaceByProjectParams{
		WorkspaceID:  workspaceID.String(),
		OccurredAt:   since,
		OccurredAt_2: daySince,
		OccurredAt_3: weekSince,
	})
	if err != nil {
		return analytics.WorkspaceStats{}, fmt.Errorf("query workspace by project: %w", err)
	}
	byProj := make(map[id.ProjectID]analytics.ProjectStatRow, len(byProjRows))
	for _, r := range byProjRows {
		pid := id.ProjectID(r.ProjectID)
		byProj[pid] = analytics.ProjectStatRow{
			ProjectID:      pid,
			DAU:            r.Dau,
			WAU:            r.Wau,
			EventsInPeriod: r.EventsInPeriod,
			LatestVersion:  r.LatestVersion,
		}
	}
	return analytics.WorkspaceStats{
		TotalDAU:    totals.TotalDau,
		TotalWAU:    totals.TotalWau,
		TotalEvents: totals.TotalEvents,
		ByProject:   byProj,
	}, nil
}

// QueryProjectSummary aggregates single-project daily series, version share, and breakdowns.
func (s *Store) QueryProjectSummary(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, since, daySince, weekSince time.Time) (analytics.ProjectStatsRaw, error) {
	q := s.q()
	ws := workspaceID.String()
	prj := projectID.String()

	totals, err := q.QueryProjectTotals(ctx, dbgen.QueryProjectTotalsParams{
		WorkspaceID:  ws,
		ProjectID:    prj,
		OccurredAt:   since,
		OccurredAt_2: daySince,
		OccurredAt_3: weekSince,
	})
	if err != nil {
		return analytics.ProjectStatsRaw{}, fmt.Errorf("query project totals: %w", err)
	}
	dailyRows, err := q.QueryProjectDaily(ctx, dbgen.QueryProjectDailyParams{
		WorkspaceID: ws,
		ProjectID:   prj,
		OccurredAt:  since,
	})
	if err != nil {
		return analytics.ProjectStatsRaw{}, fmt.Errorf("query project daily: %w", err)
	}
	daily := make([]analytics.DailyPoint, 0, len(dailyRows))
	for _, r := range dailyRows {
		daily = append(daily, analytics.DailyPoint{Day: r.Day, ActiveUsers: r.ActiveUsers, Events: r.Events})
	}

	verRows, err := q.QueryProjectVersions(ctx, dbgen.QueryProjectVersionsParams{
		WorkspaceID: ws,
		ProjectID:   prj,
		OccurredAt:  since,
	})
	if err != nil {
		return analytics.ProjectStatsRaw{}, fmt.Errorf("query project versions: %w", err)
	}
	versions := make([]analytics.VersionHealthRow, 0, len(verRows))
	for _, r := range verRows {
		versions = append(versions, analytics.VersionHealthRow{
			Version:     r.Version,
			Channel:     r.Channel,
			ActiveUsers: r.ActiveUsers,
			Events:      r.Events,
			LastSeenAt:  r.LastSeenAt,
		})
	}

	platRows, err := q.QueryProjectPlatforms(ctx, dbgen.QueryProjectPlatformsParams{
		WorkspaceID: ws,
		ProjectID:   prj,
		OccurredAt:  since,
	})
	if err != nil {
		return analytics.ProjectStatsRaw{}, fmt.Errorf("query project platforms: %w", err)
	}
	platforms := make([]analytics.BreakdownItem, 0, len(platRows))
	for _, r := range platRows {
		platforms = append(platforms, analytics.BreakdownItem{Key: r.Key, Events: r.Events, Users: r.Users})
	}

	evRows, err := q.QueryProjectTopEvents(ctx, dbgen.QueryProjectTopEventsParams{
		WorkspaceID: ws,
		ProjectID:   prj,
		OccurredAt:  since,
	})
	if err != nil {
		return analytics.ProjectStatsRaw{}, fmt.Errorf("query project top events: %w", err)
	}
	topEvents := make([]analytics.BreakdownItem, 0, len(evRows))
	for _, r := range evRows {
		topEvents = append(topEvents, analytics.BreakdownItem{Key: r.Key, Events: r.Events, Users: r.Users})
	}

	pathRows, err := q.QueryProjectTopPaths(ctx, dbgen.QueryProjectTopPathsParams{
		WorkspaceID: ws,
		ProjectID:   prj,
		OccurredAt:  since,
	})
	if err != nil {
		return analytics.ProjectStatsRaw{}, fmt.Errorf("query project top paths: %w", err)
	}
	topPaths := make([]analytics.BreakdownItem, 0, len(pathRows))
	for _, r := range pathRows {
		topPaths = append(topPaths, analytics.BreakdownItem{Key: r.Key, Events: r.Events, Users: r.Users})
	}

	return analytics.ProjectStatsRaw{
		DAU:         totals.Dau,
		WAU:         totals.Wau,
		TotalEvents: totals.TotalEvents,
		Daily:       daily,
		Versions:    versions,
		Platforms:   platforms,
		TopEvents:   topEvents,
		TopPaths:    topPaths,
	}, nil
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
