package worker

import (
	"context"
	"errors"
	"log/slog"

	"github.com/riverqueue/river"

	"solomast/internal/platform/id"
	"solomast/internal/system"
)

// Queue names partition concurrency so heavy research jobs never starve fast notifications.
const (
	QueueDefault  = "default"
	QueueResearch = "research"
	QueueNotify   = "notify"
)

// Job kind identifiers persisted in River's job table.
const (
	KindResearch = "research"
	KindNotify   = "notify"
	KindTask     = "task"
)

// TaskHandler executes the domain workload for a tracked background task.
// Implementations must respect ctx cancellation and return result metadata on success.
type TaskHandler func(ctx context.Context, task system.BackgroundTask) (map[string]any, error)

// ResearchJobArgs carries non-sensitive identifiers for a cloud research job.
// Queue payloads must never contain plaintext credentials or API keys.
type ResearchJobArgs struct {
	WorkspaceID string `json:"workspaceId"`
	TaskID      string `json:"taskId"`
	OperationID string `json:"operationId"`
}

// Kind identifies this job type in River.
func (ResearchJobArgs) Kind() string { return KindResearch }

// InsertOpts pins research jobs to the bounded research queue.
func (ResearchJobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueResearch, MaxAttempts: 1}
}

// NotifyJobArgs carries non-sensitive identifiers for a notification delivery job.
type NotifyJobArgs struct {
	WorkspaceID string `json:"workspaceId"`
	TaskID      string `json:"taskId"`
	OperationID string `json:"operationId"`
}

// Kind identifies this job type in River.
func (NotifyJobArgs) Kind() string { return KindNotify }

// InsertOpts pins notification jobs to the notify queue.
func (NotifyJobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueNotify, MaxAttempts: 3}
}

// GenericTaskJobArgs carries non-sensitive identifiers for general default-queue tasks.
type GenericTaskJobArgs struct {
	WorkspaceID string `json:"workspaceId"`
	TaskID      string `json:"taskId"`
	OperationID string `json:"operationId"`
}

// Kind identifies this job type in River.
func (GenericTaskJobArgs) Kind() string { return KindTask }

// InsertOpts pins generic tasks to the default queue.
func (GenericTaskJobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueDefault, MaxAttempts: 1}
}

type taskWorkerBase struct {
	tasks   *system.Service
	logger  *slog.Logger
	handler TaskHandler
}

func (b taskWorkerBase) execute(ctx context.Context, rawWSID, rawTaskID string) error {
	if b.tasks == nil {
		return nil
	}
	wsID, err := id.ParseWorkspace(rawWSID)
	if err != nil {
		b.logger.Error("invalid workspace id in river job", "workspace_id", rawWSID, "err", err)
		return river.JobCancel(err)
	}
	taskID, err := id.ParseTask(rawTaskID)
	if err != nil {
		b.logger.Error("invalid task id in river job", "task_id", rawTaskID, "err", err)
		return river.JobCancel(err)
	}

	task, err := b.tasks.MarkTaskRunning(ctx, wsID, taskID, "starting")
	if err != nil {
		if errors.Is(err, system.ErrTaskCanceled) {
			return river.JobCancel(err)
		}
		b.logger.Error("mark background task running failed", "task_id", taskID.String(), "err", err)
		return err
	}

	var result map[string]any
	if b.handler != nil {
		result, err = b.handler(ctx, task)
	}

	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, system.ErrTaskCanceled) {
			// Use a detached background context to persist final canceled state after ctx cancellation.
			_, _ = b.tasks.MarkTaskCanceled(context.WithoutCancel(ctx), wsID, taskID, "canceled")
			return river.JobCancel(err)
		}
		b.logger.Error("background task execution failed",
			"task_id", taskID.String(),
			"operation_id", task.OperationID.String(),
			"kind", task.Kind,
			"err", err,
		)
		_, _ = b.tasks.MarkTaskFailed(context.WithoutCancel(ctx), wsID, taskID, "TASK_EXECUTION_FAILED", "Background task failed.")
		return err
	}

	if _, err := b.tasks.MarkTaskSucceeded(ctx, wsID, taskID, result); err != nil {
		b.logger.Error("mark background task succeeded failed", "task_id", taskID.String(), "err", err)
		return err
	}
	return nil
}

type researchWorker struct {
	river.WorkerDefaults[ResearchJobArgs]
	taskWorkerBase
}

func (w *researchWorker) Work(ctx context.Context, job *river.Job[ResearchJobArgs]) error {
	return w.execute(ctx, job.Args.WorkspaceID, job.Args.TaskID)
}

type notifyWorker struct {
	river.WorkerDefaults[NotifyJobArgs]
	taskWorkerBase
}

func (w *notifyWorker) Work(ctx context.Context, job *river.Job[NotifyJobArgs]) error {
	return w.execute(ctx, job.Args.WorkspaceID, job.Args.TaskID)
}

type genericTaskWorker struct {
	river.WorkerDefaults[GenericTaskJobArgs]
	taskWorkerBase
}

func (w *genericTaskWorker) Work(ctx context.Context, job *river.Job[GenericTaskJobArgs]) error {
	return w.execute(ctx, job.Args.WorkspaceID, job.Args.TaskID)
}
