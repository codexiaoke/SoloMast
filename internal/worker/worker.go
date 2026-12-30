// Package worker registers River background job workers and enforces per-queue
// concurrency limits so heavy tasks never starve approvals or audit writes.
package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"solomast/internal/system"
)

const (
	defaultQueueWorkers  = 4
	researchQueueWorkers = 2
	notifyQueueWorkers   = 4
	stopGracePeriod      = 10 * time.Second
	riverSchema          = "river"
)

// Config configures the River background job runner and per-kind handlers.
type Config struct {
	Pool            *pgxpool.Pool
	Logger          *slog.Logger
	ResearchWorkers int
	NotifyWorkers   int
	DefaultWorkers  int
	ResearchHandler TaskHandler
	NotifyHandler   TaskHandler
	DefaultHandler  TaskHandler
}

// Runner coordinates River background job processing and transactional enqueueing.
type Runner struct {
	client          *river.Client[pgx.Tx]
	logger          *slog.Logger
	researchWorkers *researchWorker
	notifyWorkers   *notifyWorker
	genericWorkers  *genericTaskWorker
}

// New constructs a River-backed Runner when cfg.Pool is provided, or an idle
// no-op Runner when the panel starts without a PostgreSQL connection.
func New(cfg Config) (*Runner, error) {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.Pool == nil {
		return &Runner{logger: logger}, nil
	}

	defLimit := cfg.DefaultWorkers
	if defLimit <= 0 {
		defLimit = defaultQueueWorkers
	}
	resLimit := cfg.ResearchWorkers
	if resLimit <= 0 {
		resLimit = researchQueueWorkers
	}
	notLimit := cfg.NotifyWorkers
	if notLimit <= 0 {
		notLimit = notifyQueueWorkers
	}

	rWorker := &researchWorker{taskWorkerBase: taskWorkerBase{logger: logger, handler: cfg.ResearchHandler}}
	nWorker := &notifyWorker{taskWorkerBase: taskWorkerBase{logger: logger, handler: cfg.NotifyHandler}}
	gWorker := &genericTaskWorker{taskWorkerBase: taskWorkerBase{logger: logger, handler: cfg.DefaultHandler}}

	workers := river.NewWorkers()
	river.AddWorker(workers, rWorker)
	river.AddWorker(workers, nWorker)
	river.AddWorker(workers, gWorker)

	client, err := river.NewClient(riverpgxv5.New(cfg.Pool), &river.Config{
		Logger: logger,
		Schema: riverSchema,
		Queues: map[string]river.QueueConfig{
			QueueDefault:  {MaxWorkers: defLimit},
			QueueResearch: {MaxWorkers: resLimit},
			QueueNotify:   {MaxWorkers: notLimit},
		},
		Workers: workers,
	})
	if err != nil {
		return nil, fmt.Errorf("create river client: %w", err)
	}

	return &Runner{
		client:          client,
		logger:          logger,
		researchWorkers: rWorker,
		notifyWorkers:   nWorker,
		genericWorkers:  gWorker,
	}, nil
}

// BindSystemService attaches the system Service after construction so River workers
// can update background_tasks state and emit SSE progress events without circular init.
func (r *Runner) BindSystemService(svc *system.Service) {
	if r.researchWorkers != nil {
		r.researchWorkers.tasks = svc
	}
	if r.notifyWorkers != nil {
		r.notifyWorkers.tasks = svc
	}
	if r.genericWorkers != nil {
		r.genericWorkers.tasks = svc
	}
}

// BindResearchHandler attaches the cloud Harness research handler after service assembly.
func (r *Runner) BindResearchHandler(h TaskHandler) {
	if r.researchWorkers != nil {
		r.researchWorkers.handler = h
	}
}

// EnqueueTaskJobTx inserts the River job corresponding to spec inside an active
// pgx transaction so rolling back the transaction prevents the job from ever enqueuing.
func (r *Runner) EnqueueTaskJobTx(ctx context.Context, tx pgx.Tx, spec system.JobSpec) (int64, error) {
	if r.client == nil {
		return 0, errors.New("river client is not configured")
	}

	var args river.JobArgs
	switch spec.Kind {
	case KindResearch:
		args = ResearchJobArgs{
			WorkspaceID: spec.WorkspaceID.String(),
			TaskID:      spec.TaskID.String(),
			OperationID: spec.OperationID.String(),
		}
	case KindNotify:
		args = NotifyJobArgs{
			WorkspaceID: spec.WorkspaceID.String(),
			TaskID:      spec.TaskID.String(),
			OperationID: spec.OperationID.String(),
		}
	default:
		args = GenericTaskJobArgs{
			WorkspaceID: spec.WorkspaceID.String(),
			TaskID:      spec.TaskID.String(),
			OperationID: spec.OperationID.String(),
		}
	}

	var opts *river.InsertOpts
	if spec.Queue != "" {
		opts = &river.InsertOpts{Queue: spec.Queue}
	}

	res, err := r.client.InsertTx(ctx, tx, args, opts)
	if err != nil {
		return 0, fmt.Errorf("river insert tx: %w", err)
	}
	return res.Job.ID, nil
}

// CancelJob requests River to cancel a queued or currently executing job by ID.
func (r *Runner) CancelJob(ctx context.Context, riverJobID int64) error {
	if r.client == nil {
		return nil
	}
	if _, err := r.client.JobCancel(ctx, riverJobID); err != nil {
		return fmt.Errorf("river cancel job %d: %w", riverJobID, err)
	}
	return nil
}

// Start runs the River worker pools until ctx is canceled, then stops gracefully.
func (r *Runner) Start(ctx context.Context) error {
	if r.client == nil {
		<-ctx.Done()
		return nil
	}
	if err := r.client.Start(ctx); err != nil {
		return fmt.Errorf("start river client: %w", err)
	}
	<-ctx.Done()

	stopCtx, cancel := context.WithTimeout(context.Background(), stopGracePeriod)
	defer cancel()
	if err := r.client.Stop(stopCtx); err != nil {
		return fmt.Errorf("stop river client: %w", err)
	}
	return nil
}
