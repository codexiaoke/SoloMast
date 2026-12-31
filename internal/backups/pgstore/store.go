// Package pgstore implements PostgreSQL persistence for the backups domain.
package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/backups"
	"solomast/internal/backups/pgstore/dbgen"
	"solomast/internal/platform/id"
)

// Store implements backups.Store backed by PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// New constructs a backups PostgreSQL store.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) q() *dbgen.Queries {
	return dbgen.New(s.pool)
}

func mapSnapshot(r dbgen.BackupsSnapshot) backups.Snapshot {
	var prjID *id.ProjectID
	if r.ProjectID != nil && *r.ProjectID != "" {
		p := id.ProjectID(*r.ProjectID)
		prjID = &p
	}
	var manifest backups.Manifest
	if len(r.Manifest) > 0 {
		_ = json.Unmarshal(r.Manifest, &manifest)
	}
	if manifest.SectionCounts == nil {
		manifest.SectionCounts = map[string]int{}
	}
	secs := r.IncludedSections
	if secs == nil {
		secs = []string{}
	}
	return backups.Snapshot{
		ID:               r.ID,
		WorkspaceID:      id.WorkspaceID(r.WorkspaceID),
		Scope:            backups.Scope(r.Scope),
		ProjectID:        prjID,
		Label:            r.Label,
		IncludedSections: secs,
		Status:           backups.Status(r.Status),
		SizeBytes:        r.SizeBytes,
		SHA256:           r.Sha256,
		StorageRelPath:   r.StorageRelPath,
		Manifest:         manifest,
		VerifiedAt:       r.VerifiedAt,
		CreatedBy:        id.UserID(r.CreatedBy),
		CreatedAt:        r.CreatedAt,
	}
}

func mapSchedule(r dbgen.BackupsSchedule) backups.Schedule {
	secs := r.IncludedSections
	if secs == nil {
		secs = []string{}
	}
	return backups.Schedule{
		ID:               r.ID,
		WorkspaceID:      id.WorkspaceID(r.WorkspaceID),
		Enabled:          r.Enabled,
		IntervalHours:    r.IntervalHours,
		RetentionCount:   r.RetentionCount,
		IncludedSections: secs,
		LastRunAt:        r.LastRunAt,
		NextRunAt:        r.NextRunAt,
		UpdatedAt:        r.UpdatedAt,
	}
}

// ListSnapshots lists stored workspace backup snapshots.
func (s *Store) ListSnapshots(ctx context.Context, workspaceID id.WorkspaceID) ([]backups.Snapshot, error) {
	rows, err := s.q().ListSnapshots(ctx, workspaceID.String())
	if err != nil {
		return nil, fmt.Errorf("list backup snapshots: %w", err)
	}
	out := make([]backups.Snapshot, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapSnapshot(r))
	}
	return out, nil
}

// GetSnapshot loads one backup snapshot scoped to a workspace.
func (s *Store) GetSnapshot(ctx context.Context, workspaceID id.WorkspaceID, backupID string) (backups.Snapshot, error) {
	r, err := s.q().GetSnapshot(ctx, dbgen.GetSnapshotParams{
		WorkspaceID: workspaceID.String(),
		ID:          backupID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return backups.Snapshot{}, backups.ErrNotFound
		}
		return backups.Snapshot{}, fmt.Errorf("get backup snapshot: %w", err)
	}
	return mapSnapshot(r), nil
}

// InsertSnapshot persists a newly created backup snapshot record.
func (s *Store) InsertSnapshot(ctx context.Context, snap backups.Snapshot, manifestJSON []byte) (backups.Snapshot, error) {
	var prj *string
	if snap.ProjectID != nil && !snap.ProjectID.IsZero() {
		v := snap.ProjectID.String()
		prj = &v
	}
	r, err := s.q().InsertSnapshot(ctx, dbgen.InsertSnapshotParams{
		ID:               snap.ID,
		WorkspaceID:      snap.WorkspaceID.String(),
		Scope:            string(snap.Scope),
		ProjectID:        prj,
		Label:            snap.Label,
		IncludedSections: snap.IncludedSections,
		Status:           string(snap.Status),
		SizeBytes:        snap.SizeBytes,
		Sha256:           snap.SHA256,
		StorageRelPath:   snap.StorageRelPath,
		Manifest:         manifestJSON,
		CreatedBy:        snap.CreatedBy.String(),
		CreatedAt:        snap.CreatedAt,
	})
	if err != nil {
		return backups.Snapshot{}, fmt.Errorf("insert backup snapshot: %w", err)
	}
	return mapSnapshot(r), nil
}

// UpdateSnapshotVerification persists verified or corrupted status after SHA-256 inspection.
func (s *Store) UpdateSnapshotVerification(ctx context.Context, workspaceID id.WorkspaceID, backupID string, status backups.Status, verifiedAt *time.Time) (backups.Snapshot, error) {
	r, err := s.q().UpdateSnapshotVerification(ctx, dbgen.UpdateSnapshotVerificationParams{
		WorkspaceID: workspaceID.String(),
		ID:          backupID,
		Status:      string(status),
		VerifiedAt:  verifiedAt,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return backups.Snapshot{}, backups.ErrNotFound
		}
		return backups.Snapshot{}, fmt.Errorf("update backup verification: %w", err)
	}
	return mapSnapshot(r), nil
}

// DeleteSnapshot removes a backup snapshot row.
func (s *Store) DeleteSnapshot(ctx context.Context, workspaceID id.WorkspaceID, backupID string) error {
	return s.q().DeleteSnapshot(ctx, dbgen.DeleteSnapshotParams{
		WorkspaceID: workspaceID.String(),
		ID:          backupID,
	})
}

// GetSchedule loads the workspace backup schedule.
func (s *Store) GetSchedule(ctx context.Context, workspaceID id.WorkspaceID) (backups.Schedule, error) {
	r, err := s.q().GetSchedule(ctx, workspaceID.String())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return backups.Schedule{}, backups.ErrNotFound
		}
		return backups.Schedule{}, fmt.Errorf("get backup schedule: %w", err)
	}
	return mapSchedule(r), nil
}

// UpsertSchedule creates or updates the workspace recurring backup policy.
func (s *Store) UpsertSchedule(ctx context.Context, sched backups.Schedule) (backups.Schedule, error) {
	r, err := s.q().UpsertSchedule(ctx, dbgen.UpsertScheduleParams{
		ID:               sched.ID,
		WorkspaceID:      sched.WorkspaceID.String(),
		Enabled:          sched.Enabled,
		IntervalHours:    sched.IntervalHours,
		RetentionCount:   sched.RetentionCount,
		IncludedSections: sched.IncludedSections,
		LastRunAt:        sched.LastRunAt,
		NextRunAt:        sched.NextRunAt,
	})
	if err != nil {
		return backups.Schedule{}, fmt.Errorf("upsert backup schedule: %w", err)
	}
	return mapSchedule(r), nil
}
