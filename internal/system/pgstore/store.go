// Package pgstore implements the system domain Store interface against
// PostgreSQL 17 using sqlc-generated workspace-scoped queries.
package pgstore

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/platform/id"
	"solomast/internal/system"
	"solomast/internal/system/pgstore/dbgen"
)

// Store implements system.Store backed by a shared PostgreSQL 17 connection pool.
type Store struct {
	q *dbgen.Queries
}

// New constructs a PostgreSQL-backed system Store.
func New(pool *pgxpool.Pool) *Store {
	return &Store{q: dbgen.New(pool)}
}

// InsertTimelineEvent persists a timeline event on the shared pool.
func (s *Store) InsertTimelineEvent(ctx context.Context, ev system.TimelineEvent) (system.TimelineEvent, error) {
	return insertTimelineEventWith(ctx, s.q, ev)
}

// InsertTimelineEventTx persists a timeline event inside an existing caller-managed
// pgx transaction so cross-domain workflows commit business state and timeline atomically.
func (s *Store) InsertTimelineEventTx(ctx context.Context, tx pgx.Tx, ev system.TimelineEvent) error {
	_, err := insertTimelineEventWith(ctx, s.q.WithTx(tx), ev)
	return err
}

// ListTimelineEvents returns filtered, paginated timeline events strictly scoped to filter.WorkspaceID.
func (s *Store) ListTimelineEvents(ctx context.Context, filter system.ListTimelineFilter) ([]system.TimelineEvent, int64, error) {
	wsID := filter.WorkspaceID.String()
	projectID := optProjectID(filter.ProjectID)
	operationID := optOperationID(filter.OperationID)
	eventType := optString(filter.EventType)

	total, err := s.q.CountTimelineEvents(ctx, dbgen.CountTimelineEventsParams{
		WorkspaceID:  wsID,
		ProjectID:    projectID,
		OperationID:  operationID,
		EventType:    eventType,
		OccurredFrom: filter.From,
		OccurredTo:   filter.To,
	})
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}

	rows, err := s.q.ListTimelineEvents(ctx, dbgen.ListTimelineEventsParams{
		WorkspaceID:  wsID,
		ProjectID:    projectID,
		OperationID:  operationID,
		EventType:    eventType,
		OccurredFrom: filter.From,
		OccurredTo:   filter.To,
		LimitRows:    int32(filter.Limit),  //nolint:gosec // limit is bounded to <= 100 in service layer
		OffsetRows:   int32(filter.Offset), //nolint:gosec // offset is validated non-negative in service layer
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]system.TimelineEvent, 0, len(rows))
	for _, row := range rows {
		ev, convErr := toTimelineEvent(row)
		if convErr != nil {
			return nil, 0, convErr
		}
		out = append(out, ev)
	}
	return out, total, nil
}

func insertTimelineEventWith(ctx context.Context, q *dbgen.Queries, ev system.TimelineEvent) (system.TimelineEvent, error) {
	metaJSON := []byte("{}")
	if len(ev.Metadata) > 0 {
		encoded, err := json.Marshal(ev.Metadata)
		if err != nil {
			return system.TimelineEvent{}, fmt.Errorf("marshal timeline metadata: %w", err)
		}
		metaJSON = encoded
	}
	if ev.ID.IsZero() {
		ev.ID = id.NewEvent()
	}

	row, err := q.InsertTimelineEvent(ctx, dbgen.InsertTimelineEventParams{
		WorkspaceID:  ev.WorkspaceID.String(),
		ID:           ev.ID.String(),
		OperationID:  optOperationID(ev.OperationID),
		EventType:    ev.EventType,
		ActorID:      optUserID(ev.ActorID),
		ProjectID:    optProjectID(ev.ProjectID),
		ResourceType: ev.ResourceType,
		ResourceID:   ev.ResourceID,
		Summary:      ev.Summary,
		Metadata:     metaJSON,
		OccurredAt:   ev.OccurredAt,
		ReceivedAt:   ev.ReceivedAt,
	})
	if err != nil {
		return system.TimelineEvent{}, err
	}
	return toTimelineEvent(row)
}

func toTimelineEvent(row dbgen.TimelineEvent) (system.TimelineEvent, error) {
	meta := map[string]any{}
	if len(row.Metadata) > 0 {
		if err := json.Unmarshal(row.Metadata, &meta); err != nil {
			return system.TimelineEvent{}, fmt.Errorf("unmarshal timeline metadata: %w", err)
		}
	}
	var opID id.OperationID
	if row.OperationID != nil {
		opID = id.OperationID(*row.OperationID)
	}
	var actorID id.UserID
	if row.ActorID != nil {
		actorID = id.UserID(*row.ActorID)
	}
	var prjID id.ProjectID
	if row.ProjectID != nil {
		prjID = id.ProjectID(*row.ProjectID)
	}
	return system.TimelineEvent{
		ID:           id.EventID(row.ID),
		WorkspaceID:  id.WorkspaceID(row.WorkspaceID),
		OperationID:  opID,
		EventType:    row.EventType,
		ActorID:      actorID,
		ProjectID:    prjID,
		ResourceType: row.ResourceType,
		ResourceID:   row.ResourceID,
		Summary:      row.Summary,
		Metadata:     meta,
		OccurredAt:   row.OccurredAt,
		ReceivedAt:   row.ReceivedAt,
	}, nil
}

func optString(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func optUserID(v id.UserID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func optProjectID(v id.ProjectID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func optOperationID(v id.OperationID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}
