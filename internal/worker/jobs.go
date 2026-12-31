package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"solomast/internal/delivery"
	"solomast/internal/notify"
	"solomast/internal/platform/id"
	"solomast/internal/system"
)

// Queue names partition concurrency so heavy research jobs never starve fast notifications.
const (
	QueueDefault  = "default"
	QueueGit      = "git"
	QueueResearch = "research"
	QueueNotify   = "notify"
)

// Job kind identifiers persisted in River's job table.
const (
	KindResearch       = "research"
	KindNotify         = "notify"
	KindNotifyDelivery = "notify.delivery"
	KindTask           = "task"
	KindGitBackup      = "git.backup"
	KindGitMirror      = "git.mirror"
	KindGitImport      = "git.import"
	KindGitWebhook     = "git.webhook"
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

// GitImportJobArgs contains only task routing identifiers.
type GitImportJobArgs GenericTaskJobArgs

// Kind separates repository migrations from the generic job handler.
func (GitImportJobArgs) Kind() string { return KindGitImport }

// InsertOpts permits receipt recovery after a worker interruption.
func (GitImportJobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueGit, MaxAttempts: 3}
}

type gitImportWorker struct {
	river.WorkerDefaults[GitImportJobArgs]
	taskWorkerBase
}

func (w *gitImportWorker) Timeout(*river.Job[GitImportJobArgs]) time.Duration {
	return 33 * time.Minute
}

func (w *gitImportWorker) Work(ctx context.Context, job *river.Job[GitImportJobArgs]) error {
	ws, err := id.ParseWorkspace(job.Args.WorkspaceID)
	if err != nil {
		return river.JobCancel(errors.New("invalid Git workspace"))
	}
	key, err := id.ParseTask(job.Args.TaskID)
	if err != nil {
		return river.JobCancel(errors.New("invalid Git task"))
	}
	if w.tasks == nil || w.handler == nil {
		return errors.New("repository import handler unavailable")
	}
	task, err := w.tasks.MarkTaskRunning(ctx, ws, key, "starting")
	if errors.Is(err, system.ErrTaskCanceled) {
		return river.JobCancel(err)
	}
	if err != nil {
		return errors.New("cannot start Git task")
	}
	if task.Status.IsTerminal() {
		return nil
	}
	if task.Kind != KindGitImport || task.OperationID.String() != job.Args.OperationID || task.ResourceType != "repository_import" {
		return river.JobCancel(errors.New("invalid Git task binding"))
	}
	result, err := w.handler(ctx, task)
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	switch {
	case errors.Is(err, system.ErrTaskCanceled):
		if _, e := w.tasks.MarkTaskCanceled(finish, ws, key, "canceled"); e != nil {
			return errors.New("cannot cancel Git task")
		}
		return river.JobCancel(system.ErrTaskCanceled)
	case err != nil:
		if !errors.Is(err, delivery.ErrImportFailed) && job.Attempt < job.MaxAttempts {
			return errors.New("repository import attempt incomplete")
		}
		w.logger.Error("Git import failed", "task_id", task.ID.String(), "operation_id", task.OperationID.String())
		_, err = w.tasks.MarkTaskFailed(finish, ws, key, "GIT_IMPORT_FAILED", "Git import failed.")
	case result["status"] == "partial":
		_, err = w.tasks.MarkTaskFailed(finish, ws, key, "GIT_IMPORT_PARTIAL", "Import requires attention. See the verification report.")
	default:
		_, err = w.tasks.MarkTaskSucceeded(finish, ws, key, result)
	}
	if err != nil {
		return errors.New("cannot finalize Git task")
	}
	return nil
}

// GitWebhookJobArgs excludes payloads, endpoints and credential references.
type GitWebhookJobArgs struct {
	WorkspaceID string `json:"workspaceId"`
	DeliveryID  string `json:"deliveryId"`
}

// Kind routes webhook attempts separately from task notifications.
func (GitWebhookJobArgs) Kind() string { return KindGitWebhook }

// InsertOpts allows the initial send and at most three automatic retries.
func (GitWebhookJobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueNotify, MaxAttempts: 4}
}

type gitWebhookWorker struct {
	river.WorkerDefaults[GitWebhookJobArgs]
	service *delivery.WebhookService
}

func (w *gitWebhookWorker) Work(ctx context.Context, job *river.Job[GitWebhookJobArgs]) error {
	if _, err := id.ParseWorkspace(job.Args.WorkspaceID); err != nil || !id.ValidGitWebhookDelivery(job.Args.DeliveryID) {
		return river.JobCancel(errors.New("invalid webhook job"))
	}
	if w.service == nil {
		return errors.New("webhook service unavailable")
	}
	if err := w.service.ExecuteDelivery(ctx, job.Args.WorkspaceID, job.Args.DeliveryID, job.ID); err != nil {
		return errors.New("webhook attempt unsuccessful")
	}
	return nil
}

// GitMirrorJobArgs keeps credentials and approval data out of River.
type GitMirrorJobArgs delivery.MirrorTask

// Kind separates scheduled and manual mirror operations from imports.
func (GitMirrorJobArgs) Kind() string { return KindGitMirror }

// InsertOpts allows retrying interrupted database transitions without resending Git writes.
func (GitMirrorJobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueGit, MaxAttempts: 3}
}

type gitMirrorWorker struct {
	river.WorkerDefaults[GitMirrorJobArgs]
	service *delivery.MirrorService
}

func (w *gitMirrorWorker) Timeout(*river.Job[GitMirrorJobArgs]) time.Duration {
	return 32 * time.Minute
}

func (w *gitMirrorWorker) Work(ctx context.Context, job *river.Job[GitMirrorJobArgs]) error {
	t := delivery.MirrorTask(job.Args)
	_, wsErr := id.ParseWorkspace(t.WorkspaceID)
	_, opErr := id.ParseOperation(t.OperationID)
	if wsErr != nil || opErr != nil || !id.ValidGitMirror(t.MirrorID) {
		return river.JobCancel(errors.New("invalid mirror job"))
	}
	if w.service == nil {
		return errors.New("mirror service unavailable")
	}
	if err := w.service.ExecuteMirrorSync(ctx, t); err != nil {
		if retry, ok := errors.AsType[*delivery.RetryAfterError](err); ok {
			return river.JobSnooze(retry.Delay)
		}
		return errors.New("mirror receipt pending")
	}
	return nil
}

// GitBackupJobArgs carries only the durable timer binding.
type GitBackupJobArgs delivery.BackupTask

// Kind routes repository backup timers to their dedicated handler.
func (GitBackupJobArgs) Kind() string { return KindGitBackup }

// InsertOpts shares the bounded Git pool with imports and mirrors.
func (GitBackupJobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueGit, MaxAttempts: 3}
}

type gitBackupWorker struct {
	river.WorkerDefaults[GitBackupJobArgs]
	service *delivery.Service
}

func (w *gitBackupWorker) Timeout(*river.Job[GitBackupJobArgs]) time.Duration {
	return 32 * time.Minute
}

func (w *gitBackupWorker) Work(ctx context.Context, job *river.Job[GitBackupJobArgs]) error {
	t := delivery.BackupTask(job.Args)
	_, wsErr := id.ParseWorkspace(t.WorkspaceID)
	_, opErr := id.ParseOperation(t.OperationID)
	if wsErr != nil || opErr != nil || !id.ValidRepository(t.RepositoryID) {
		return river.JobCancel(errors.New("invalid Git backup job"))
	}
	if w.service == nil {
		return errors.New("repository backup service unavailable")
	}
	if err := w.service.ExecuteBackup(ctx, t); err != nil {
		if retry, ok := errors.AsType[*delivery.RetryAfterError](err); ok {
			return river.JobSnooze(retry.Delay)
		}
		return errors.New("repository backup receipt pending")
	}
	return nil
}

type gitWebhookOutboxArgs struct {
	WorkspaceID string `json:"workspaceId,omitempty"`
	OutboxID    string `json:"outboxId,omitempty"`
}

func (gitWebhookOutboxArgs) Kind() string { return "git.webhook.outbox" }
func (gitWebhookOutboxArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueNotify, MaxAttempts: 3}
}

type gitWebhookOutboxWorker struct {
	river.WorkerDefaults[gitWebhookOutboxArgs]
	delivery *gitWebhookWorker
}

func (w *gitWebhookOutboxWorker) Work(ctx context.Context, job *river.Job[gitWebhookOutboxArgs]) error {
	args := job.Args
	if args.WorkspaceID != "" || args.OutboxID != "" {
		_, wsErr := id.ParseWorkspace(args.WorkspaceID)
		_, eventErr := id.ParseEvent(args.OutboxID)
		if wsErr != nil || eventErr != nil {
			return river.JobCancel(errors.New("invalid webhook outbox job"))
		}
	}
	if w.delivery.service == nil || w.delivery.service.DispatchOutbox(ctx, args.WorkspaceID, args.OutboxID) != nil {
		return errors.New("webhook dispatch unavailable")
	}
	return nil
}

// NotifyDeliveryJobArgs routes one external channel delivery without carrying secrets.
type NotifyDeliveryJobArgs struct {
	WorkspaceID string `json:"workspaceId"`
	DeliveryID  string `json:"deliveryId"`
}

// Kind identifies external notification channel delivery jobs in River.
func (NotifyDeliveryJobArgs) Kind() string { return KindNotifyDelivery }

// InsertOpts pins external notification deliveries to the notify queue with bounded retries.
func (NotifyDeliveryJobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueNotify, MaxAttempts: 3}
}

type notifyDeliveryWorker struct {
	river.WorkerDefaults[NotifyDeliveryJobArgs]
	service *notify.Service
}

func (w *notifyDeliveryWorker) Work(ctx context.Context, job *river.Job[NotifyDeliveryJobArgs]) error {
	wsID, err := id.ParseWorkspace(job.Args.WorkspaceID)
	if err != nil || !id.ValidNotifyDelivery(job.Args.DeliveryID) {
		return river.JobCancel(errors.New("invalid notify delivery job"))
	}
	if w.service == nil {
		return errors.New("notify service unavailable")
	}
	if err := w.service.ExecuteDelivery(ctx, wsID, job.Args.DeliveryID); err != nil {
		return errors.New("notify delivery attempt unsuccessful")
	}
	return nil
}
