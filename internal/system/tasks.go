package system

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

const (
	defaultTaskLimit = 20
	maxTaskLimit     = 100
	maxTaskOffset    = 1_000_000
	maxTaskTitleLen  = 200
)

// EnqueueTask persists a background_tasks row and enqueues its River job inside
// a single database transaction. If any step in the transaction fails, neither
// the task record nor the River job is committed.
func (s *Service) EnqueueTask(ctx context.Context, in EnqueueTaskInput) (BackgroundTask, error) {
	if in.WorkspaceID.IsZero() {
		return BackgroundTask{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return BackgroundTask{}, err
	}

	kind := strings.TrimSpace(in.Kind)
	title := strings.TrimSpace(in.Title)
	if kind == "" {
		return BackgroundTask{}, apperr.InvalidArgument("INVALID_TASK_KIND", "Task kind is required.")
	}
	if title == "" || len(title) > maxTaskTitleLen {
		return BackgroundTask{}, apperr.InvalidArgument("INVALID_TASK_TITLE", "Task title must be 1-200 characters.")
	}
	queue := strings.TrimSpace(in.Queue)
	if queue == "" {
		queue = "default"
	}

	opID := in.OperationID
	if opID.IsZero() {
		opID = id.NewOperation()
	}
	taskID := id.NewTask()
	now := s.clock.Now().UTC()
	var created BackgroundTask

	err := s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		created, txErr = tx.CreateBackgroundTask(ctx, BackgroundTask{
			ID:           taskID,
			WorkspaceID:  in.WorkspaceID,
			OperationID:  opID,
			Kind:         kind,
			Queue:        queue,
			Title:        title,
			Status:       TaskStatusQueued,
			CurrentStep:  strings.TrimSpace(in.CurrentStep),
			ResourceType: strings.TrimSpace(in.ResourceType),
			ResourceID:   strings.TrimSpace(in.ResourceID),
			ProjectID:    in.ProjectID,
			IdeaID:       in.IdeaID,
			ActorID:      in.ActorID,
			Payload:      sanitizeMetadata(in.Payload),
		})
		if txErr != nil {
			return fmt.Errorf("create background task: %w", txErr)
		}

		riverJobID, txErr := tx.EnqueueJobTx(ctx, JobSpec{
			Kind:        kind,
			Queue:       queue,
			WorkspaceID: in.WorkspaceID,
			TaskID:      created.ID,
			OperationID: created.OperationID,
		})
		if txErr != nil {
			return fmt.Errorf("enqueue river job: %w", txErr)
		}
		if riverJobID > 0 {
			created, txErr = tx.AttachBackgroundTaskRiverJob(ctx, in.WorkspaceID, created.ID, riverJobID)
			if txErr != nil {
				return fmt.Errorf("attach river job id: %w", txErr)
			}
		}

		if _, txErr = tx.InsertTimelineEvent(ctx, TimelineEvent{
			ID:           id.NewEvent(),
			WorkspaceID:  in.WorkspaceID,
			OperationID:  created.OperationID,
			EventType:    "task.queued",
			ActorID:      in.ActorID,
			ProjectID:    in.ProjectID,
			ResourceType: "task",
			ResourceID:   created.ID.String(),
			Summary:      fmt.Sprintf("Queued background task %q", created.Title),
			Metadata: map[string]any{
				"kind":  created.Kind,
				"queue": created.Queue,
			},
			OccurredAt: now,
			ReceivedAt: now,
		}); txErr != nil {
			return fmt.Errorf("record task queued timeline: %w", txErr)
		}

		if in.AfterEnqueueHook != nil {
			if txErr = in.AfterEnqueueHook(ctx); txErr != nil {
				return txErr
			}
		}
		return nil
	})
	if err != nil {
		return BackgroundTask{}, err
	}

	s.publishTaskEvent("task.queued", created)
	return created, nil
}

// ListTasks returns paginated background tasks within workspaceID after checking read access.
func (s *Service) ListTasks(ctx context.Context, actorID id.UserID, filter ListTasksFilter) (TaskPage, error) {
	if filter.WorkspaceID.IsZero() {
		return TaskPage{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, filter.WorkspaceID); err != nil {
		return TaskPage{}, err
	}
	if filter.Status != nil && !isValidTaskStatus(*filter.Status) {
		return TaskPage{}, apperr.InvalidArgument("INVALID_TASK_STATUS", "Unsupported task status filter.")
	}

	filter.Kind = strings.TrimSpace(filter.Kind)
	if filter.Limit <= 0 {
		filter.Limit = defaultTaskLimit
	}
	if filter.Limit > maxTaskLimit {
		filter.Limit = maxTaskLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	if filter.Offset > maxTaskOffset {
		filter.Offset = maxTaskOffset
	}

	items, total, err := s.store.ListBackgroundTasks(ctx, filter)
	if err != nil {
		return TaskPage{}, fmt.Errorf("list background tasks: %w", err)
	}
	return TaskPage{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	}, nil
}

// GetTask returns a single background task after verifying workspace read access.
func (s *Service) GetTask(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, taskID id.TaskID) (BackgroundTask, error) {
	if workspaceID.IsZero() || taskID.IsZero() {
		return BackgroundTask{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and task ID are required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return BackgroundTask{}, err
	}
	task, err := s.store.GetBackgroundTask(ctx, workspaceID, taskID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return BackgroundTask{}, apperr.NotFound("TASK_NOT_FOUND", "Background task not found in this workspace.")
		}
		return BackgroundTask{}, fmt.Errorf("get background task: %w", err)
	}
	return task, nil
}

// RequestCancelTask transitions a queued task directly to canceled or marks a running
// task as canceling and propagates cancellation to River outside the DB transaction.
func (s *Service) RequestCancelTask(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, taskID id.TaskID) (BackgroundTask, error) {
	if workspaceID.IsZero() || taskID.IsZero() {
		return BackgroundTask{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and task ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return BackgroundTask{}, err
	}

	now := s.clock.Now().UTC()
	var (
		updated       BackgroundTask
		riverJobID    *int64
		emittedEvent  string
	)

	err := s.store.InTx(ctx, func(tx Tx) error {
		current, txErr := tx.LockBackgroundTask(ctx, workspaceID, taskID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("TASK_NOT_FOUND", "Background task not found in this workspace.")
			}
			return fmt.Errorf("lock background task: %w", txErr)
		}

		// Re-verify write access after locking so revoked members cannot control in-flight tasks.
		if txErr = s.access.CanWriteWorkspace(ctx, actorID, workspaceID); txErr != nil {
			return txErr
		}

		if current.Status.IsTerminal() {
			return apperr.Conflict("TASK_ALREADY_FINISHED", "Completed or canceled tasks cannot be canceled.")
		}
		if current.Status == TaskStatusCanceling {
			updated = current
			riverJobID = current.RiverJobID
			return nil
		}

		next := current
		next.CancelRequestedAt = &now
		next.CancelRequestedBy = actorID
		riverJobID = current.RiverJobID

		if current.Status == TaskStatusQueued {
			next.Status = TaskStatusCanceled
			next.CurrentStep = "canceled before start"
			next.FinishedAt = &now
			emittedEvent = "task.canceled"
		} else {
			next.Status = TaskStatusCanceling
			next.CurrentStep = "canceling"
			emittedEvent = "task.canceling"
		}

		updated, txErr = tx.UpdateBackgroundTaskState(ctx, next)
		if txErr != nil {
			return fmt.Errorf("update task cancel status: %w", txErr)
		}

		if _, txErr = tx.InsertTimelineEvent(ctx, TimelineEvent{
			ID:           id.NewEvent(),
			WorkspaceID:  workspaceID,
			OperationID:  updated.OperationID,
			EventType:    emittedEvent,
			ActorID:      actorID,
			ProjectID:    updated.ProjectID,
			ResourceType: "task",
			ResourceID:   updated.ID.String(),
			Summary:      fmt.Sprintf("Requested cancellation for task %q (%s)", updated.Title, updated.Status),
			OccurredAt:   now,
			ReceivedAt:   now,
		}); txErr != nil {
			return fmt.Errorf("record task cancel timeline: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return BackgroundTask{}, err
	}

	// Propagate cancellation to River AFTER committing DB state so River never runs on
	// an uncommitted transaction and slow cancel calls never hold row locks.
	if s.canceler != nil && riverJobID != nil && *riverJobID > 0 {
		_ = s.canceler.CancelJob(ctx, *riverJobID)
	}
	if emittedEvent != "" {
		s.publishTaskEvent(emittedEvent, updated)
	}
	return updated, nil
}

// MarkTaskRunning transitions a queued task into running and increments attempt count.
// If the task was already canceled or marked canceling before execution started, it
// converges immediately to canceled and returns ErrTaskCanceled.
func (s *Service) MarkTaskRunning(ctx context.Context, workspaceID id.WorkspaceID, taskID id.TaskID, step string) (BackgroundTask, error) {
	now := s.clock.Now().UTC()
	var (
		updated  BackgroundTask
		canceled bool
	)

	err := s.store.InTx(ctx, func(tx Tx) error {
		current, txErr := tx.LockBackgroundTask(ctx, workspaceID, taskID)
		if txErr != nil {
			return fmt.Errorf("lock task for start: %w", txErr)
		}
		if current.Status == TaskStatusCanceled || current.Status == TaskStatusCanceling {
			canceled = true
			if current.Status == TaskStatusCanceling {
				current.Status = TaskStatusCanceled
				current.CurrentStep = "canceled"
				current.FinishedAt = &now
				updated, txErr = tx.UpdateBackgroundTaskState(ctx, current)
				return txErr
			}
			updated = current
			return nil
		}
		if current.Status.IsTerminal() {
			updated = current
			return nil
		}

		current.Status = TaskStatusRunning
		current.Attempts++
		if current.StartedAt == nil {
			current.StartedAt = &now
		}
		if trimmed := strings.TrimSpace(step); trimmed != "" {
			current.CurrentStep = trimmed
		}
		updated, txErr = tx.UpdateBackgroundTaskState(ctx, current)
		return txErr
	})
	if err != nil {
		return BackgroundTask{}, err
	}
	if canceled {
		s.publishTaskEvent("task.canceled", updated)
		return updated, ErrTaskCanceled
	}
	s.publishTaskEvent("task.running", updated)
	return updated, nil
}

// UpdateTaskProgress updates the current step and optional percentage (0..100) of an
// active task and emits a real-time SSE progress event.
func (s *Service) UpdateTaskProgress(ctx context.Context, workspaceID id.WorkspaceID, taskID id.TaskID, step string, progress *int16) (BackgroundTask, error) {
	if progress != nil && (*progress < 0 || *progress > 100) {
		return BackgroundTask{}, apperr.InvalidArgument("INVALID_PROGRESS", "Task progress must be between 0 and 100.")
	}

	var updated BackgroundTask
	err := s.store.InTx(ctx, func(tx Tx) error {
		current, txErr := tx.LockBackgroundTask(ctx, workspaceID, taskID)
		if txErr != nil {
			return fmt.Errorf("lock task for progress: %w", txErr)
		}
		if current.Status.IsTerminal() {
			updated = current
			return nil
		}
		if trimmed := strings.TrimSpace(step); trimmed != "" {
			current.CurrentStep = trimmed
		}
		if progress != nil {
			p := *progress
			current.Progress = &p
		}
		updated, txErr = tx.UpdateBackgroundTaskState(ctx, current)
		return txErr
	})
	if err != nil {
		return BackgroundTask{}, err
	}
	s.publishTaskEvent("task.progress", updated)
	return updated, nil
}

// MarkTaskSucceeded finalizes a running task as succeeded unless cancellation was already
// requested, in which case it converges safely to canceled.
func (s *Service) MarkTaskSucceeded(ctx context.Context, workspaceID id.WorkspaceID, taskID id.TaskID, result map[string]any) (BackgroundTask, error) {
	now := s.clock.Now().UTC()
	var (
		updated   BackgroundTask
		eventType = "task.succeeded"
	)

	err := s.store.InTx(ctx, func(tx Tx) error {
		current, txErr := tx.LockBackgroundTask(ctx, workspaceID, taskID)
		if txErr != nil {
			return fmt.Errorf("lock task for completion: %w", txErr)
		}
		if current.Status == TaskStatusCanceled || current.Status == TaskStatusCanceling {
			current.Status = TaskStatusCanceled
			current.CurrentStep = "canceled"
			current.FinishedAt = &now
			eventType = "task.canceled"
		} else {
			done := int16(100)
			current.Status = TaskStatusSucceeded
			current.CurrentStep = "completed"
			current.Progress = &done
			current.Result = sanitizeMetadata(result)
			current.FinishedAt = &now
		}

		updated, txErr = tx.UpdateBackgroundTaskState(ctx, current)
		if txErr != nil {
			return txErr
		}
		_, txErr = tx.InsertTimelineEvent(ctx, TimelineEvent{
			ID:           id.NewEvent(),
			WorkspaceID:  workspaceID,
			OperationID:  updated.OperationID,
			EventType:    eventType,
			ActorID:      updated.ActorID,
			ProjectID:    updated.ProjectID,
			ResourceType: "task",
			ResourceID:   updated.ID.String(),
			Summary:      fmt.Sprintf("Background task %q %s", updated.Title, updated.Status),
			OccurredAt:   now,
			ReceivedAt:   now,
		})
		return txErr
	})
	if err != nil {
		return BackgroundTask{}, err
	}
	s.publishTaskEvent(eventType, updated)
	return updated, nil
}

// MarkTaskCanceled converges a queued, running, or canceling task to canceled.
func (s *Service) MarkTaskCanceled(ctx context.Context, workspaceID id.WorkspaceID, taskID id.TaskID, step string) (BackgroundTask, error) {
	now := s.clock.Now().UTC()
	var updated BackgroundTask

	err := s.store.InTx(ctx, func(tx Tx) error {
		current, txErr := tx.LockBackgroundTask(ctx, workspaceID, taskID)
		if txErr != nil {
			return fmt.Errorf("lock task for cancel convergence: %w", txErr)
		}
		if current.Status == TaskStatusCanceled {
			updated = current
			return nil
		}
		current.Status = TaskStatusCanceled
		if trimmed := strings.TrimSpace(step); trimmed != "" {
			current.CurrentStep = trimmed
		} else {
			current.CurrentStep = "canceled"
		}
		current.FinishedAt = &now
		updated, txErr = tx.UpdateBackgroundTaskState(ctx, current)
		if txErr != nil {
			return txErr
		}
		_, txErr = tx.InsertTimelineEvent(ctx, TimelineEvent{
			ID:           id.NewEvent(),
			WorkspaceID:  workspaceID,
			OperationID:  updated.OperationID,
			EventType:    "task.canceled",
			ActorID:      updated.ActorID,
			ProjectID:    updated.ProjectID,
			ResourceType: "task",
			ResourceID:   updated.ID.String(),
			Summary:      fmt.Sprintf("Background task %q canceled", updated.Title),
			OccurredAt:   now,
			ReceivedAt:   now,
		})
		return txErr
	})
	if err != nil {
		return BackgroundTask{}, err
	}
	s.publishTaskEvent("task.canceled", updated)
	return updated, nil
}

// MarkTaskFailed records a sanitized error code and message and marks the task failed.
func (s *Service) MarkTaskFailed(ctx context.Context, workspaceID id.WorkspaceID, taskID id.TaskID, code, message string) (BackgroundTask, error) {
	now := s.clock.Now().UTC()
	var updated BackgroundTask

	err := s.store.InTx(ctx, func(tx Tx) error {
		current, txErr := tx.LockBackgroundTask(ctx, workspaceID, taskID)
		if txErr != nil {
			return fmt.Errorf("lock task for failure: %w", txErr)
		}
		if current.Status == TaskStatusCanceled || current.Status == TaskStatusCanceling {
			current.Status = TaskStatusCanceled
			current.CurrentStep = "canceled"
			current.FinishedAt = &now
		} else {
			current.Status = TaskStatusFailed
			current.CurrentStep = "failed"
			current.ErrorCode = strings.TrimSpace(code)
			current.ErrorMessage = strings.TrimSpace(message)
			current.FinishedAt = &now
		}
		updated, txErr = tx.UpdateBackgroundTaskState(ctx, current)
		if txErr != nil {
			return txErr
		}
		_, txErr = tx.InsertTimelineEvent(ctx, TimelineEvent{
			ID:           id.NewEvent(),
			WorkspaceID:  workspaceID,
			OperationID:  updated.OperationID,
			EventType:    "task." + string(updated.Status),
			ActorID:      updated.ActorID,
			ProjectID:    updated.ProjectID,
			ResourceType: "task",
			ResourceID:   updated.ID.String(),
			Summary:      fmt.Sprintf("Background task %q %s", updated.Title, updated.Status),
			Metadata: map[string]any{
				"errorCode": updated.ErrorCode,
			},
			OccurredAt: now,
			ReceivedAt: now,
		})
		return txErr
	})
	if err != nil {
		return BackgroundTask{}, err
	}
	s.publishTaskEvent("task."+string(updated.Status), updated)
	return updated, nil
}

func (s *Service) publishTaskEvent(eventType string, task BackgroundTask) {
	if s.events == nil {
		return
	}
	s.events.PublishWorkspaceEvent(task.WorkspaceID, eventType, map[string]any{
		"taskId":       task.ID.String(),
		"operationId":  task.OperationID.String(),
		"kind":         task.Kind,
		"status":       string(task.Status),
		"currentStep":  task.CurrentStep,
		"progress":     task.Progress,
		"errorCode":    task.ErrorCode,
		"errorMessage": task.ErrorMessage,
		"updatedAt":    task.UpdatedAt,
	})
}

func isValidTaskStatus(s TaskStatus) bool {
	switch s {
	case TaskStatusQueued, TaskStatusRunning, TaskStatusCanceling, TaskStatusCanceled, TaskStatusSucceeded, TaskStatusFailed:
		return true
	default:
		return false
	}
}
