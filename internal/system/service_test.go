package system_test

import (
	"context"
	"errors"
	"maps"
	"sync"
	"testing"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/id"
	"solomast/internal/system"
)

type fakeAccess struct {
	allowed map[string]bool
}

func (f *fakeAccess) CanReadWorkspace(_ context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error {
	if f.allowed[workspaceID.String()+":"+actorID.String()] {
		return nil
	}
	return apperr.Forbidden("WORKSPACE_ACCESS_DENIED", "forbidden")
}

func (f *fakeAccess) CanWriteWorkspace(_ context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error {
	return f.CanReadWorkspace(context.Background(), actorID, workspaceID)
}

type memoryStore struct {
	mu       sync.Mutex
	events   []system.TimelineEvent
	tasks    map[id.TaskID]system.BackgroundTask
	enqueued []system.JobSpec
	nextJob  int64
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		tasks: make(map[id.TaskID]system.BackgroundTask),
	}
}

func (m *memoryStore) InTx(_ context.Context, fn func(system.Tx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	tx := &memoryTx{
		events:   append([]system.TimelineEvent(nil), m.events...),
		tasks:    make(map[id.TaskID]system.BackgroundTask, len(m.tasks)),
		enqueued: append([]system.JobSpec(nil), m.enqueued...),
		nextJob:  m.nextJob,
	}
	maps.Copy(tx.tasks, m.tasks)
	if err := fn(tx); err != nil {
		return err
	}
	m.events = tx.events
	m.tasks = tx.tasks
	m.enqueued = tx.enqueued
	m.nextJob = tx.nextJob
	return nil
}

func (m *memoryStore) view(fn func(*memoryTx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	tx := &memoryTx{
		events:   m.events,
		tasks:    m.tasks,
		enqueued: m.enqueued,
		nextJob:  m.nextJob,
	}
	err := fn(tx)
	m.events = tx.events
	m.enqueued = tx.enqueued
	m.nextJob = tx.nextJob
	return err
}

func (m *memoryStore) InsertTimelineEvent(ctx context.Context, ev system.TimelineEvent) (system.TimelineEvent, error) {
	var out system.TimelineEvent
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.InsertTimelineEvent(ctx, ev); return e })
	return out, err
}

func (m *memoryStore) ListTimelineEvents(ctx context.Context, filter system.ListTimelineFilter) ([]system.TimelineEvent, int64, error) {
	var items []system.TimelineEvent
	var total int64
	err := m.view(func(tx *memoryTx) error { var e error; items, total, e = tx.ListTimelineEvents(ctx, filter); return e })
	return items, total, err
}

func (m *memoryStore) CreateBackgroundTask(ctx context.Context, task system.BackgroundTask) (system.BackgroundTask, error) {
	var out system.BackgroundTask
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.CreateBackgroundTask(ctx, task); return e })
	return out, err
}

func (m *memoryStore) AttachBackgroundTaskRiverJob(ctx context.Context, wsID id.WorkspaceID, taskID id.TaskID, riverJobID int64) (system.BackgroundTask, error) {
	var out system.BackgroundTask
	err := m.view(func(tx *memoryTx) error {
		var e error
		out, e = tx.AttachBackgroundTaskRiverJob(ctx, wsID, taskID, riverJobID)
		return e
	})
	return out, err
}

func (m *memoryStore) GetBackgroundTask(ctx context.Context, wsID id.WorkspaceID, taskID id.TaskID) (system.BackgroundTask, error) {
	var out system.BackgroundTask
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.GetBackgroundTask(ctx, wsID, taskID); return e })
	return out, err
}

func (m *memoryStore) LockBackgroundTask(ctx context.Context, wsID id.WorkspaceID, taskID id.TaskID) (system.BackgroundTask, error) {
	return m.GetBackgroundTask(ctx, wsID, taskID)
}

func (m *memoryStore) UpdateBackgroundTaskState(ctx context.Context, task system.BackgroundTask) (system.BackgroundTask, error) {
	var out system.BackgroundTask
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.UpdateBackgroundTaskState(ctx, task); return e })
	return out, err
}

func (m *memoryStore) ListBackgroundTasks(ctx context.Context, filter system.ListTasksFilter) ([]system.BackgroundTask, int64, error) {
	var items []system.BackgroundTask
	var total int64
	err := m.view(func(tx *memoryTx) error { var e error; items, total, e = tx.ListBackgroundTasks(ctx, filter); return e })
	return items, total, err
}

func (m *memoryStore) EnqueueJobTx(ctx context.Context, job system.JobSpec) (int64, error) {
	var out int64
	err := m.view(func(tx *memoryTx) error { var e error; out, e = tx.EnqueueJobTx(ctx, job); return e })
	return out, err
}

type memoryTx struct {
	events   []system.TimelineEvent
	tasks    map[id.TaskID]system.BackgroundTask
	enqueued []system.JobSpec
	nextJob  int64
}

func (t *memoryTx) InsertTimelineEvent(_ context.Context, ev system.TimelineEvent) (system.TimelineEvent, error) {
	t.events = append(t.events, ev)
	return ev, nil
}

func (t *memoryTx) ListTimelineEvents(_ context.Context, filter system.ListTimelineFilter) ([]system.TimelineEvent, int64, error) {
	var matched []system.TimelineEvent
	for _, ev := range t.events {
		if ev.WorkspaceID != filter.WorkspaceID {
			continue
		}
		if !filter.ProjectID.IsZero() && ev.ProjectID != filter.ProjectID {
			continue
		}
		if !filter.OperationID.IsZero() && ev.OperationID != filter.OperationID {
			continue
		}
		if filter.EventType != "" && ev.EventType != filter.EventType {
			continue
		}
		if filter.From != nil && ev.OccurredAt.Before(*filter.From) {
			continue
		}
		if filter.To != nil && ev.OccurredAt.After(*filter.To) {
			continue
		}
		matched = append(matched, ev)
	}
	total := int64(len(matched))
	if filter.Offset >= len(matched) {
		return nil, total, nil
	}
	end := min(filter.Offset+filter.Limit, len(matched))
	return matched[filter.Offset:end], total, nil
}

func (t *memoryTx) CreateBackgroundTask(_ context.Context, task system.BackgroundTask) (system.BackgroundTask, error) {
	t.tasks[task.ID] = task
	return task, nil
}

func (t *memoryTx) AttachBackgroundTaskRiverJob(_ context.Context, wsID id.WorkspaceID, taskID id.TaskID, riverJobID int64) (system.BackgroundTask, error) {
	task, ok := t.tasks[taskID]
	if !ok || task.WorkspaceID != wsID {
		return system.BackgroundTask{}, system.ErrNotFound
	}
	task.RiverJobID = &riverJobID
	t.tasks[taskID] = task
	return task, nil
}

func (t *memoryTx) GetBackgroundTask(_ context.Context, wsID id.WorkspaceID, taskID id.TaskID) (system.BackgroundTask, error) {
	task, ok := t.tasks[taskID]
	if !ok || task.WorkspaceID != wsID {
		return system.BackgroundTask{}, system.ErrNotFound
	}
	return task, nil
}

func (t *memoryTx) LockBackgroundTask(ctx context.Context, wsID id.WorkspaceID, taskID id.TaskID) (system.BackgroundTask, error) {
	return t.GetBackgroundTask(ctx, wsID, taskID)
}

func (t *memoryTx) UpdateBackgroundTaskState(_ context.Context, task system.BackgroundTask) (system.BackgroundTask, error) {
	existing, ok := t.tasks[task.ID]
	if !ok || existing.WorkspaceID != task.WorkspaceID {
		return system.BackgroundTask{}, system.ErrNotFound
	}
	t.tasks[task.ID] = task
	return task, nil
}

func (t *memoryTx) ListBackgroundTasks(_ context.Context, filter system.ListTasksFilter) ([]system.BackgroundTask, int64, error) {
	var matched []system.BackgroundTask
	for _, task := range t.tasks {
		if task.WorkspaceID != filter.WorkspaceID {
			continue
		}
		if filter.Status != nil && task.Status != *filter.Status {
			continue
		}
		if filter.Kind != "" && task.Kind != filter.Kind {
			continue
		}
		matched = append(matched, task)
	}
	return matched, int64(len(matched)), nil
}

func (t *memoryTx) EnqueueJobTx(_ context.Context, job system.JobSpec) (int64, error) {
	t.nextJob++
	t.enqueued = append(t.enqueued, job)
	return t.nextJob, nil
}

type fakeCanceler struct {
	canceled []int64
}

func (c *fakeCanceler) CancelJob(_ context.Context, jobID int64) error {
	c.canceled = append(c.canceled, jobID)
	return nil
}

type fakeSink struct {
	events []string
}

func (s *fakeSink) PublishWorkspaceEvent(_ id.WorkspaceID, eventType string, _ any) {
	s.events = append(s.events, eventType)
}

func TestTimelineAuthorizationIsolationAndRedaction(t *testing.T) {
	t.Parallel()

	wsA := id.NewWorkspace()
	wsB := id.NewWorkspace()
	userA := id.NewUser()
	userB := id.NewUser()

	acc := &fakeAccess{allowed: map[string]bool{
		wsA.String() + ":" + userA.String(): true,
		wsB.String() + ":" + userB.String(): true,
	}}
	store := newMemoryStore()
	now := time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC)
	svc, err := system.New(store, acc, clock.Fixed{Current: now})
	if err != nil {
		t.Fatalf("system.New: %v", err)
	}

	ctx := t.Context()
	evA, err := svc.RecordEvent(ctx, system.TimelineEvent{
		WorkspaceID:  wsA,
		EventType:    "idea.created",
		ActorID:      userA,
		ResourceType: "idea",
		ResourceID:   id.NewIdea().String(),
		Summary:      "Captured idea",
		Metadata: map[string]any{
			"title":     "test",
			"api_token": "should-never-persist",
		},
	})
	if err != nil {
		t.Fatalf("RecordEvent wsA: %v", err)
	}
	if evA.Metadata["api_token"] != "[REDACTED]" {
		t.Fatalf("expected sensitive metadata key redacted, got %v", evA.Metadata["api_token"])
	}

	if _, err := svc.RecordEvent(ctx, system.TimelineEvent{
		WorkspaceID:  wsB,
		EventType:    "idea.created",
		ActorID:      userB,
		ResourceType: "idea",
		ResourceID:   id.NewIdea().String(),
		Summary:      "Workspace B idea",
	}); err != nil {
		t.Fatalf("RecordEvent wsB: %v", err)
	}

	page, err := svc.ListTimeline(ctx, userA, system.ListTimelineFilter{WorkspaceID: wsA})
	if err != nil {
		t.Fatalf("ListTimeline wsA: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].WorkspaceID != wsA {
		t.Fatalf("unexpected wsA timeline page: %+v", page)
	}

	_, err = svc.ListTimeline(ctx, userA, system.ListTimelineFilter{WorkspaceID: wsB})
	if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindForbidden {
		t.Fatalf("cross-workspace ListTimeline err = %v, want 403", err)
	}

	from := now.Add(time.Hour)
	to := now
	_, err = svc.ListTimeline(ctx, userA, system.ListTimelineFilter{
		WorkspaceID: wsA,
		From:        &from,
		To:          &to,
	})
	if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindInvalidArgument {
		t.Fatalf("invalid time range err = %v, want 400", err)
	}
}

func TestBackgroundTaskStateMachineAndRollback(t *testing.T) {
	t.Parallel()

	ws := id.NewWorkspace()
	user := id.NewUser()
	acc := &fakeAccess{allowed: map[string]bool{ws.String() + ":" + user.String(): true}}
	store := newMemoryStore()
	canceler := &fakeCanceler{}
	sink := &fakeSink{}

	svc, err := system.New(
		store,
		acc,
		clock.Fixed{Current: time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)},
		system.WithJobCanceler(canceler),
		system.WithEventSink(sink),
	)
	if err != nil {
		t.Fatalf("system.New: %v", err)
	}

	ctx := t.Context()

	// Transaction rollback must not commit task or enqueued job.
	if _, err := svc.EnqueueTask(ctx, system.EnqueueTaskInput{
		ActorID:     user,
		WorkspaceID: ws,
		Kind:        "research",
		Queue:       "research",
		Title:       "Should rollback",
		AfterEnqueueHook: func(context.Context) error {
			return errors.New("abort transaction")
		},
	}); err == nil {
		t.Fatalf("expected rollback error")
	}
	if len(store.tasks) != 0 || len(store.enqueued) != 0 {
		t.Fatalf("expected 0 tasks and 0 jobs after rollback, got tasks=%d jobs=%d", len(store.tasks), len(store.enqueued))
	}

	// Canceling a queued task converges directly to canceled.
	tQueued, err := svc.EnqueueTask(ctx, system.EnqueueTaskInput{
		ActorID:     user,
		WorkspaceID: ws,
		Kind:        "research",
		Queue:       "research",
		Title:       "Queued task",
		Payload:     map[string]any{"api_key": "must-redact"},
	})
	if err != nil {
		t.Fatalf("EnqueueTask queued: %v", err)
	}
	if tQueued.Payload["api_key"] != "[REDACTED]" {
		t.Fatalf("expected task payload api_key redacted, got %v", tQueued.Payload["api_key"])
	}

	canceledQueued, err := svc.RequestCancelTask(ctx, user, ws, tQueued.ID)
	if err != nil {
		t.Fatalf("RequestCancelTask queued: %v", err)
	}
	if canceledQueued.Status != system.TaskStatusCanceled {
		t.Fatalf("queued cancel status = %q, want canceled", canceledQueued.Status)
	}
	if _, err := svc.MarkTaskRunning(ctx, ws, tQueued.ID, "start"); !errors.Is(err, system.ErrTaskCanceled) {
		t.Fatalf("MarkTaskRunning on canceled task err = %v, want ErrTaskCanceled", err)
	}

	// Canceling a running task moves to canceling, signals River, and converges to canceled.
	tRunning, err := svc.EnqueueTask(ctx, system.EnqueueTaskInput{
		ActorID:     user,
		WorkspaceID: ws,
		Kind:        "research",
		Queue:       "research",
		Title:       "Running task",
	})
	if err != nil {
		t.Fatalf("EnqueueTask running: %v", err)
	}
	if _, err := svc.MarkTaskRunning(ctx, ws, tRunning.ID, "searching"); err != nil {
		t.Fatalf("MarkTaskRunning: %v", err)
	}
	canceling, err := svc.RequestCancelTask(ctx, user, ws, tRunning.ID)
	if err != nil {
		t.Fatalf("RequestCancelTask running: %v", err)
	}
	if canceling.Status != system.TaskStatusCanceling {
		t.Fatalf("running cancel status = %q, want canceling", canceling.Status)
	}
	if len(canceler.canceled) != 2 {
		t.Fatalf("expected JobCancel called twice, got %v", canceler.canceled)
	}

	converged, err := svc.MarkTaskCanceled(ctx, ws, tRunning.ID, "worker stopped")
	if err != nil {
		t.Fatalf("MarkTaskCanceled: %v", err)
	}
	if converged.Status != system.TaskStatusCanceled {
		t.Fatalf("converged status = %q, want canceled", converged.Status)
	}

	// Canceling a terminal task must return 409.
	if _, err := svc.RequestCancelTask(ctx, user, ws, tRunning.ID); err == nil {
		t.Fatalf("expected canceling terminal task to fail")
	}
}
