// Package pgstore implements the system domain Store and Tx interfaces against
// PostgreSQL 17 using sqlc-generated workspace-scoped queries and short pgx transactions.
package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/system"
	"solomast/internal/system/pgstore/dbgen"
)

// JobEnqueuerTx inserts a River background job inside an existing pgx transaction.
type JobEnqueuerTx func(ctx context.Context, tx pgx.Tx, job system.JobSpec) (int64, error)

// Store implements system.Store backed by a shared PostgreSQL 17 connection pool.
type Store struct {
	pool    *pgxpool.Pool
	enqueue JobEnqueuerTx
	txStore
}

// New constructs a PostgreSQL-backed system Store with an optional transactional River enqueuer.
func New(pool *pgxpool.Pool, enqueue ...JobEnqueuerTx) *Store {
	var fn JobEnqueuerTx
	if len(enqueue) > 0 {
		fn = enqueue[0]
	}
	return &Store{
		pool:    pool,
		enqueue: fn,
		txStore: txStore{q: dbgen.New(pool), enqueue: fn},
	}
}

// InTx executes fn inside a short PostgreSQL transaction bound to sqlc queries.
func (s *Store) InTx(ctx context.Context, fn func(system.Tx) error) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(&txStore{
			q:       s.q.WithTx(tx),
			tx:      tx,
			enqueue: s.enqueue,
		})
	})
}

// InsertTimelineEventTx persists a timeline event inside an existing caller-managed
// pgx transaction so cross-domain workflows commit business state and timeline atomically.
func (s *Store) InsertTimelineEventTx(ctx context.Context, tx pgx.Tx, ev system.TimelineEvent) error {
	_, err := insertTimelineEventWith(ctx, s.q.WithTx(tx), ev)
	return err
}

type txStore struct {
	q       *dbgen.Queries
	tx      pgx.Tx
	enqueue JobEnqueuerTx
}

func (s *txStore) InsertTimelineEvent(ctx context.Context, ev system.TimelineEvent) (system.TimelineEvent, error) {
	return insertTimelineEventWith(ctx, s.q, ev)
}

func (s *txStore) ListTimelineEvents(ctx context.Context, filter system.ListTimelineFilter) ([]system.TimelineEvent, int64, error) {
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
		OffsetRows:   int32(filter.Offset), //nolint:gosec // offset is bounded to <= 1_000_000 in service layer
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

func (s *txStore) CreateBackgroundTask(ctx context.Context, task system.BackgroundTask) (system.BackgroundTask, error) {
	payloadJSON, err := marshalJSONMap(task.Payload)
	if err != nil {
		return system.BackgroundTask{}, fmt.Errorf("marshal task payload: %w", err)
	}
	row, err := s.q.CreateBackgroundTask(ctx, dbgen.CreateBackgroundTaskParams{
		WorkspaceID:  task.WorkspaceID.String(),
		ID:           task.ID.String(),
		OperationID:  task.OperationID.String(),
		Kind:         task.Kind,
		Queue:        task.Queue,
		Title:        task.Title,
		CurrentStep:  task.CurrentStep,
		Progress:     task.Progress,
		ResourceType: task.ResourceType,
		ResourceID:   task.ResourceID,
		ProjectID:    optProjectID(task.ProjectID),
		IdeaID:       optIdeaID(task.IdeaID),
		ActorID:      task.ActorID.String(),
		Payload:      payloadJSON,
	})
	if err != nil {
		return system.BackgroundTask{}, err
	}
	return toBackgroundTask(row)
}

func (s *txStore) AttachBackgroundTaskRiverJob(ctx context.Context, workspaceID id.WorkspaceID, taskID id.TaskID, riverJobID int64) (system.BackgroundTask, error) {
	row, err := s.q.AttachBackgroundTaskRiverJob(ctx, dbgen.AttachBackgroundTaskRiverJobParams{
		WorkspaceID: workspaceID.String(),
		ID:          taskID.String(),
		RiverJobID:  &riverJobID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return system.BackgroundTask{}, system.ErrNotFound
		}
		return system.BackgroundTask{}, err
	}
	return toBackgroundTask(row)
}

func (s *txStore) GetBackgroundTask(ctx context.Context, workspaceID id.WorkspaceID, taskID id.TaskID) (system.BackgroundTask, error) {
	row, err := s.q.GetBackgroundTask(ctx, dbgen.GetBackgroundTaskParams{
		WorkspaceID: workspaceID.String(),
		ID:          taskID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return system.BackgroundTask{}, system.ErrNotFound
		}
		return system.BackgroundTask{}, err
	}
	return toBackgroundTask(row)
}

func (s *txStore) LockBackgroundTask(ctx context.Context, workspaceID id.WorkspaceID, taskID id.TaskID) (system.BackgroundTask, error) {
	row, err := s.q.LockBackgroundTask(ctx, dbgen.LockBackgroundTaskParams{
		WorkspaceID: workspaceID.String(),
		ID:          taskID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return system.BackgroundTask{}, system.ErrNotFound
		}
		return system.BackgroundTask{}, err
	}
	return toBackgroundTask(row)
}

func (s *txStore) UpdateBackgroundTaskState(ctx context.Context, task system.BackgroundTask) (system.BackgroundTask, error) {
	resultJSON, err := marshalJSONMap(task.Result)
	if err != nil {
		return system.BackgroundTask{}, fmt.Errorf("marshal task result: %w", err)
	}
	row, err := s.q.UpdateBackgroundTaskState(ctx, dbgen.UpdateBackgroundTaskStateParams{
		WorkspaceID:       task.WorkspaceID.String(),
		ID:                task.ID.String(),
		Status:            string(task.Status),
		CurrentStep:       task.CurrentStep,
		Progress:          task.Progress,
		Result:            resultJSON,
		ErrorCode:         task.ErrorCode,
		ErrorMessage:      task.ErrorMessage,
		Attempts:          task.Attempts,
		StartedAt:         task.StartedAt,
		FinishedAt:        task.FinishedAt,
		CancelRequestedAt: task.CancelRequestedAt,
		CancelRequestedBy: optUserID(task.CancelRequestedBy),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return system.BackgroundTask{}, system.ErrNotFound
		}
		return system.BackgroundTask{}, err
	}
	return toBackgroundTask(row)
}

func (s *txStore) ListBackgroundTasks(ctx context.Context, filter system.ListTasksFilter) ([]system.BackgroundTask, int64, error) {
	wsID := filter.WorkspaceID.String()
	var statusPtr *string
	if filter.Status != nil {
		st := string(*filter.Status)
		statusPtr = &st
	}
	kindPtr := optString(filter.Kind)
	projectID := optProjectID(filter.ProjectID)
	ideaID := optIdeaID(filter.IdeaID)

	total, err := s.q.CountBackgroundTasks(ctx, dbgen.CountBackgroundTasksParams{
		WorkspaceID: wsID,
		Status:      statusPtr,
		Kind:        kindPtr,
		ProjectID:   projectID,
		IdeaID:      ideaID,
	})
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}

	rows, err := s.q.ListBackgroundTasks(ctx, dbgen.ListBackgroundTasksParams{
		WorkspaceID: wsID,
		Status:      statusPtr,
		Kind:        kindPtr,
		ProjectID:   projectID,
		IdeaID:      ideaID,
		LimitRows:   int32(filter.Limit),  //nolint:gosec // limit is bounded to <= 100 in service layer
		OffsetRows:  int32(filter.Offset), //nolint:gosec // offset is bounded to <= 1_000_000 in service layer
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]system.BackgroundTask, 0, len(rows))
	for _, row := range rows {
		task, convErr := toBackgroundTask(row)
		if convErr != nil {
			return nil, 0, convErr
		}
		out = append(out, task)
	}
	return out, total, nil
}

func (s *txStore) EnqueueJobTx(ctx context.Context, job system.JobSpec) (int64, error) {
	if s.enqueue == nil {
		return 0, nil
	}
	if s.tx == nil {
		return 0, errors.New("transactional river enqueue requires active transaction")
	}
	return s.enqueue(ctx, s.tx, job)
}

func insertTimelineEventWith(ctx context.Context, q *dbgen.Queries, ev system.TimelineEvent) (system.TimelineEvent, error) {
	metaJSON, err := marshalJSONMap(ev.Metadata)
	if err != nil {
		return system.TimelineEvent{}, fmt.Errorf("marshal timeline metadata: %w", err)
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

func toTimelineEvent(row dbgen.SystemTimelineEvent) (system.TimelineEvent, error) {
	meta, err := unmarshalJSONMap(row.Metadata)
	if err != nil {
		return system.TimelineEvent{}, fmt.Errorf("unmarshal timeline metadata: %w", err)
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

func toBackgroundTask(row dbgen.SystemBackgroundTask) (system.BackgroundTask, error) {
	payload, err := unmarshalJSONMap(row.Payload)
	if err != nil {
		return system.BackgroundTask{}, fmt.Errorf("unmarshal task payload: %w", err)
	}
	result, err := unmarshalJSONMap(row.Result)
	if err != nil {
		return system.BackgroundTask{}, fmt.Errorf("unmarshal task result: %w", err)
	}
	var prjID id.ProjectID
	if row.ProjectID != nil {
		prjID = id.ProjectID(*row.ProjectID)
	}
	var ideaID id.IdeaID
	if row.IdeaID != nil {
		ideaID = id.IdeaID(*row.IdeaID)
	}
	var cancelBy id.UserID
	if row.CancelRequestedBy != nil {
		cancelBy = id.UserID(*row.CancelRequestedBy)
	}
	return system.BackgroundTask{
		ID:                id.TaskID(row.ID),
		WorkspaceID:       id.WorkspaceID(row.WorkspaceID),
		OperationID:       id.OperationID(row.OperationID),
		Kind:              row.Kind,
		Queue:             row.Queue,
		Title:             row.Title,
		Status:            system.TaskStatus(row.Status),
		CurrentStep:       row.CurrentStep,
		Progress:          row.Progress,
		ResourceType:      row.ResourceType,
		ResourceID:        row.ResourceID,
		ProjectID:         prjID,
		IdeaID:            ideaID,
		ActorID:           id.UserID(row.ActorID),
		RiverJobID:        row.RiverJobID,
		Payload:           payload,
		Result:            result,
		ErrorCode:         row.ErrorCode,
		ErrorMessage:      row.ErrorMessage,
		Attempts:          row.Attempts,
		StartedAt:         row.StartedAt,
		FinishedAt:        row.FinishedAt,
		CancelRequestedAt: row.CancelRequestedAt,
		CancelRequestedBy: cancelBy,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}, nil
}

func marshalJSONMap(in map[string]any) ([]byte, error) {
	if len(in) == 0 {
		return []byte("{}"), nil
	}
	return json.Marshal(in)
}

func unmarshalJSONMap(raw []byte) (map[string]any, error) {
	out := map[string]any{}
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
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

func optIdeaID(v id.IdeaID) *string {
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
