// Package system owns panel-wide operational coordination primitives including
// the unified workspace-scoped operation timeline and persistent background task center.
package system

import (
	"context"
	"errors"
	"time"

	"solomast/internal/platform/id"
)

// Sentinel errors returned by Store implementations and mapped by Service.
var (
	// ErrNotFound reports that the target task or record does not exist in the workspace.
	ErrNotFound = errors.New("system: not found")
	// ErrTaskCanceled reports that a task was canceled before or during execution.
	ErrTaskCanceled = errors.New("system: task canceled")
)

// TimelineEvent represents a persisted workspace-scoped operation timeline record.
type TimelineEvent struct {
	ID           id.EventID
	WorkspaceID  id.WorkspaceID
	OperationID  id.OperationID
	EventType    string
	ActorID      id.UserID
	ProjectID    id.ProjectID
	ResourceType string
	ResourceID   string
	Summary      string
	Metadata     map[string]any
	OccurredAt   time.Time
	ReceivedAt   time.Time
}

// ListTimelineFilter filters paginated timeline queries inside a single workspace.
type ListTimelineFilter struct {
	WorkspaceID id.WorkspaceID
	ProjectID   id.ProjectID
	OperationID id.OperationID
	EventType   string
	From        *time.Time
	To          *time.Time
	Limit       int
	Offset      int
}

// TimelinePage holds a paginated slice of timeline events and the matching total count.
type TimelinePage struct {
	Items  []TimelineEvent
	Total  int64
	Limit  int
	Offset int
}

// TaskStatus models the persistent background task lifecycle state machine.
type TaskStatus string

const (
	// TaskStatusQueued indicates the task is persisted and waiting for a worker slot.
	TaskStatusQueued TaskStatus = "queued"
	// TaskStatusRunning indicates a worker is actively executing the task.
	TaskStatusRunning TaskStatus = "running"
	// TaskStatusCanceling indicates cancellation was requested while the task was running.
	TaskStatusCanceling TaskStatus = "canceling"
	// TaskStatusCanceled indicates the task stopped due to cancellation.
	TaskStatusCanceled TaskStatus = "canceled"
	// TaskStatusSucceeded indicates the task finished cleanly.
	TaskStatusSucceeded TaskStatus = "succeeded"
	// TaskStatusFailed indicates the task terminated with an error.
	TaskStatusFailed TaskStatus = "failed"
)

// IsTerminal reports whether a task status represents a completed lifecycle state.
func (s TaskStatus) IsTerminal() bool {
	return s == TaskStatusCanceled || s == TaskStatusSucceeded || s == TaskStatusFailed
}

// BackgroundTask represents a durable, workspace-scoped asynchronous operation.
type BackgroundTask struct {
	ID                id.TaskID
	WorkspaceID       id.WorkspaceID
	OperationID       id.OperationID
	Kind              string
	Queue             string
	Title             string
	Status            TaskStatus
	CurrentStep       string
	Progress          *int16
	ResourceType      string
	ResourceID        string
	ProjectID         id.ProjectID
	IdeaID            id.IdeaID
	ActorID           id.UserID
	RiverJobID        *int64
	Payload           map[string]any
	Result            map[string]any
	ErrorCode         string
	ErrorMessage      string
	Attempts          int32
	StartedAt         *time.Time
	FinishedAt        *time.Time
	CancelRequestedAt *time.Time
	CancelRequestedBy id.UserID
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// EnqueueTaskInput holds parameters for creating and transactionally enqueueing a task.
type EnqueueTaskInput struct {
	ActorID      id.UserID
	WorkspaceID  id.WorkspaceID
	OperationID  id.OperationID
	Kind         string
	Queue        string
	Title        string
	CurrentStep  string
	ResourceType string
	ResourceID   string
	ProjectID    id.ProjectID
	IdeaID       id.IdeaID
	Payload      map[string]any
	// AfterEnqueueHook runs inside the same DB transaction after River enqueueing,
	// allowing tests or callers to perform extra atomic writes or verify rollback behavior.
	AfterEnqueueHook func(ctx context.Context) error
}

// ListTasksFilter filters paginated background task queries within a workspace.
type ListTasksFilter struct {
	WorkspaceID id.WorkspaceID
	Status      *TaskStatus
	Kind        string
	ProjectID   id.ProjectID
	IdeaID      id.IdeaID
	Limit       int
	Offset      int
}

// TaskPage holds a paginated slice of background tasks and matching total count.
type TaskPage struct {
	Items  []BackgroundTask
	Total  int64
	Limit  int
	Offset int
}

// JobSpec describes a sanitized background job to insert inside the same DB transaction.
type JobSpec struct {
	Kind        string
	Queue       string
	WorkspaceID id.WorkspaceID
	TaskID      id.TaskID
	OperationID id.OperationID
}

// JobCanceler propagates task cancellation to the underlying River job runner.
type JobCanceler interface {
	CancelJob(ctx context.Context, riverJobID int64) error
}

// EventSink pushes real-time workspace-scoped progress updates to live SSE subscribers.
type EventSink interface {
	PublishWorkspaceEvent(workspaceID id.WorkspaceID, eventType string, payload any)
}

// AccessChecker verifies whether the caller can read or control resources in a workspace.
type AccessChecker interface {
	CanReadWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
	CanWriteWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
}

// Store defines the persistence boundary required by the system domain.
type Store interface {
	Tx
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Tx defines transactional persistence operations owned by the system domain.
type Tx interface {
	InsertTimelineEvent(ctx context.Context, ev TimelineEvent) (TimelineEvent, error)
	ListTimelineEvents(ctx context.Context, filter ListTimelineFilter) ([]TimelineEvent, int64, error)

	CreateBackgroundTask(ctx context.Context, task BackgroundTask) (BackgroundTask, error)
	AttachBackgroundTaskRiverJob(ctx context.Context, workspaceID id.WorkspaceID, taskID id.TaskID, riverJobID int64) (BackgroundTask, error)
	GetBackgroundTask(ctx context.Context, workspaceID id.WorkspaceID, taskID id.TaskID) (BackgroundTask, error)
	LockBackgroundTask(ctx context.Context, workspaceID id.WorkspaceID, taskID id.TaskID) (BackgroundTask, error)
	UpdateBackgroundTaskState(ctx context.Context, task BackgroundTask) (BackgroundTask, error)
	ListBackgroundTasks(ctx context.Context, filter ListTasksFilter) ([]BackgroundTask, int64, error)

	EnqueueJobTx(ctx context.Context, job JobSpec) (int64, error)
}
