package worker_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/system"
	systempg "solomast/internal/system/pgstore"
	"solomast/internal/worker"
)

func TestRiverTransactionalRollbackAndCancelConvergence(t *testing.T) {
	t.Parallel()

	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()
	clk := clock.Real()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	cipher, err := crypto.DeriveEnvelopeCipher("worker-pg-test-master-key-2026")
	if err != nil {
		t.Fatalf("DeriveEnvelopeCipher: %v", err)
	}
	accessSvc, err := access.New(accesspg.New(pool), access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("access.New: %v", err)
	}
	boot, err := accessSvc.Bootstrap(ctx, access.BootstrapInput{
		Username: "workeradmin",
		Password: "worker-test-password-2026!",
	})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	runningStarted := make(chan id.TaskID, 1)

	runner, err := worker.New(worker.Config{
		Pool:            pool,
		Logger:          logger,
		ResearchWorkers: 2,
		NotifyWorkers:   2,
		ResearchHandler: func(jobCtx context.Context, task system.BackgroundTask) (map[string]any, error) {
			if task.Payload["mode"] == "wait_cancel" {
				select {
				case runningStarted <- task.ID:
				default:
				}
				<-jobCtx.Done()
				return nil, jobCtx.Err()
			}
			return map[string]any{"summary": "research completed"}, nil
		},
	})
	if err != nil {
		t.Fatalf("worker.New: %v", err)
	}

	sysStore := systempg.New(pool, runner.EnqueueTaskJobTx)
	sysSvc, err := system.New(sysStore, accessSvc, clk, system.WithJobCanceler(runner))
	if err != nil {
		t.Fatalf("system.New: %v", err)
	}
	runner.BindSystemService(sysSvc)

	// 1. Transaction rollback MUST prevent any River job from being enqueued.
	if _, err := sysSvc.EnqueueTask(ctx, system.EnqueueTaskInput{
		ActorID:     boot.User.ID,
		WorkspaceID: boot.DefaultWorkspace.ID,
		Kind:        worker.KindResearch,
		Queue:       worker.QueueResearch,
		Title:       "Rolled back research job",
		AfterEnqueueHook: func(context.Context) error {
			return errors.New("force transaction rollback")
		},
	}); err == nil {
		t.Fatalf("expected EnqueueTask rollback error")
	}

	var taskCount, riverCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM system.background_tasks`).Scan(&taskCount); err != nil {
		t.Fatalf("count background_tasks: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM river.river_job`).Scan(&riverCount); err != nil {
		t.Fatalf("count river_job: %v", err)
	}
	if taskCount != 0 || riverCount != 0 {
		t.Fatalf("expected 0 tasks and 0 river jobs after rollback, got tasks=%d river_job=%d", taskCount, riverCount)
	}

	// Start the River worker pool in the background with explicit lifecycle cancellation.
	runCtx, cancelRunner := context.WithCancel(ctx)
	runnerDone := make(chan error, 1)
	go func() {
		runnerDone <- runner.Start(runCtx)
	}()
	t.Cleanup(func() {
		cancelRunner()
		if startErr := <-runnerDone; startErr != nil {
			t.Errorf("runner.Start exit error: %v", startErr)
		}
	})

	// 2. Normal enqueued research job completes and marks background_task succeeded.
	okTask, err := sysSvc.EnqueueTask(ctx, system.EnqueueTaskInput{
		ActorID:     boot.User.ID,
		WorkspaceID: boot.DefaultWorkspace.ID,
		Kind:        worker.KindResearch,
		Queue:       worker.QueueResearch,
		Title:       "Fast research task",
		Payload:     map[string]any{"mode": "fast"},
	})
	if err != nil {
		t.Fatalf("EnqueueTask fast: %v", err)
	}
	waitForTaskStatus(t, sysSvc, boot.User.ID, boot.DefaultWorkspace.ID, okTask.ID, system.TaskStatusSucceeded)

	// 3. Running job canceled mid-flight via RequestCancelTask converges cleanly to canceled.
	longTask, err := sysSvc.EnqueueTask(ctx, system.EnqueueTaskInput{
		ActorID:     boot.User.ID,
		WorkspaceID: boot.DefaultWorkspace.ID,
		Kind:        worker.KindResearch,
		Queue:       worker.QueueResearch,
		Title:       "Cancellable research task",
		Payload:     map[string]any{"mode": "wait_cancel"},
	})
	if err != nil {
		t.Fatalf("EnqueueTask wait_cancel: %v", err)
	}

	select {
	case <-runningStarted:
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for cancellable River job to start running")
	}

	cancelResp, err := sysSvc.RequestCancelTask(ctx, boot.User.ID, boot.DefaultWorkspace.ID, longTask.ID)
	if err != nil {
		t.Fatalf("RequestCancelTask: %v", err)
	}
	if cancelResp.Status != system.TaskStatusCanceling && cancelResp.Status != system.TaskStatusCanceled {
		t.Fatalf("expected canceling/canceled immediately after RequestCancelTask, got %q", cancelResp.Status)
	}
	waitForTaskStatus(t, sysSvc, boot.User.ID, boot.DefaultWorkspace.ID, longTask.ID, system.TaskStatusCanceled)
}

func waitForTaskStatus(
	t *testing.T,
	svc *system.Service,
	actorID id.UserID,
	wsID id.WorkspaceID,
	taskID id.TaskID,
	want system.TaskStatus,
) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		got, err := svc.GetTask(t.Context(), actorID, wsID, taskID)
		if err == nil && got.Status == want {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	got, _ := svc.GetTask(t.Context(), actorID, wsID, taskID)
	t.Fatalf("task %s status = %q, timed out waiting for %q", taskID, got.Status, want)
}
