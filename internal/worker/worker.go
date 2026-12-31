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

	"solomast/internal/delivery"
	"solomast/internal/notify"
	"solomast/internal/platform/id"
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
	retentionWorker      *metricRetentionWorker
	renewWorker          *renewWorker
	client               *river.Client[pgx.Tx]
	logger               *slog.Logger
	researchWorkers      *researchWorker
	notifyWorkers        *notifyWorker
	genericWorkers       *genericTaskWorker
	gitWorker            *gitImportWorker
	backupWorker         *gitBackupWorker
	mirrorWorker         *gitMirrorWorker
	webhookWorker        *gitWebhookWorker
	notifyDeliveryWorker *notifyDeliveryWorker
	reserveImport        func(context.Context, pgx.Tx, delivery.RepositoryImport, string) error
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

	gitWorker := &gitImportWorker{taskWorkerBase: taskWorkerBase{logger: logger}}
	workers := river.NewWorkers()
	retention := &metricRetentionWorker{}
	river.AddWorker(workers, retention)
	renewals := &renewWorker{}
	river.AddWorker(workers, renewals)
	backupWorker := &gitBackupWorker{}
	river.AddWorker(workers, backupWorker)
	mirrorWorker := &gitMirrorWorker{}
	river.AddWorker(workers, mirrorWorker)
	webhookWorker := &gitWebhookWorker{}
	river.AddWorker(workers, webhookWorker)
	river.AddWorker(workers, &gitWebhookOutboxWorker{delivery: webhookWorker})
	notifyDelWorker := &notifyDeliveryWorker{}
	river.AddWorker(workers, notifyDelWorker)
	river.AddWorker(workers, gitWorker)
	river.AddWorker(workers, rWorker)
	river.AddWorker(workers, nWorker)
	river.AddWorker(workers, gWorker)

	client, err := river.NewClient(riverpgxv5.New(cfg.Pool), &river.Config{
		Logger: logger,
		Schema: riverSchema,
		Queues: map[string]river.QueueConfig{
			QueueDefault:  {MaxWorkers: defLimit},
			QueueGit:      {MaxWorkers: 2},
			QueueResearch: {MaxWorkers: resLimit},
			QueueNotify:   {MaxWorkers: notLimit},
		},
		Workers: workers,
	})
	if err != nil {
		return nil, fmt.Errorf("create river client: %w", err)
	}

	return &Runner{
		retentionWorker:      retention,
		renewWorker:          renewals,
		client:               client,
		logger:               logger,
		researchWorkers:      rWorker,
		notifyWorkers:        nWorker,
		genericWorkers:       gWorker,
		gitWorker:            gitWorker,
		backupWorker:         backupWorker,
		mirrorWorker:         mirrorWorker,
		webhookWorker:        webhookWorker,
		notifyDeliveryWorker: notifyDelWorker,
	}, nil
}

// BindSystemService attaches the system Service after construction so River workers
// can update background_tasks state and emit SSE progress events without circular init.
func (r *Runner) BindSystemService(svc *system.Service) {
	if r.gitWorker != nil {
		r.gitWorker.tasks = svc
	}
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
	case KindGitImport:
		// system.EnqueueTask allocates the task ID and owns this transaction. Fail
		// closed if a generic caller tries to enqueue without the corresponding reservation.
		plan, ok := ctx.Value(importPlanKey{}).(importPlan)
		if !ok || r.reserveImport == nil || plan.job.OperationID != spec.OperationID.String() || plan.job.WorkspaceID != spec.WorkspaceID.String() || spec.Queue != QueueGit {
			return 0, errors.New("missing Git import reservation")
		}
		plan.job.TaskID = spec.TaskID.String()
		if err := r.reserveImport(ctx, tx, plan.job, plan.previous); err != nil {
			return 0, err
		}
		args = GitImportJobArgs{WorkspaceID: plan.job.WorkspaceID, TaskID: plan.job.TaskID, OperationID: plan.job.OperationID}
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

// BindGitImportHandler installs both sides of the transactional import workflow before Start.
func (r *Runner) BindGitImportHandler(handler TaskHandler, reserve func(context.Context, pgx.Tx, delivery.RepositoryImport, string) error) {
	if r.gitWorker != nil {
		r.gitWorker.handler = handler
		r.reserveImport = reserve
	}
}

type importPlanKey struct{}
type importPlan struct {
	job      delivery.RepositoryImport
	previous string
}

// EnqueueGitImport keeps the full plan in process until the transactional enqueue callback.
// The River payload and task center never receive the source or its vault reference.
func (r *Runner) EnqueueGitImport(ctx context.Context, job delivery.RepositoryImport, previous string) (system.BackgroundTask, error) {
	if r.gitWorker == nil || r.gitWorker.tasks == nil || r.gitWorker.handler == nil {
		return system.BackgroundTask{}, errors.New("repository import worker unavailable")
	}
	ctx = context.WithValue(ctx, importPlanKey{}, importPlan{job, previous})
	return r.gitWorker.tasks.EnqueueTask(ctx, system.EnqueueTaskInput{
		ActorID: id.UserID(job.OwnerID), WorkspaceID: id.WorkspaceID(job.WorkspaceID), OperationID: id.OperationID(job.OperationID),
		Kind: KindGitImport, Queue: QueueGit, Title: "Import Git repository", CurrentStep: "queued",
		ResourceType: "repository_import", ResourceID: job.ID,
		Payload: map[string]any{"importId": job.ID, "repositoryId": job.RepositoryID},
	})
}

// BindGitWebhookHandler attaches the delivery service before the worker pool starts.
func (r *Runner) BindGitWebhookHandler(service *delivery.WebhookService) {
	if r.webhookWorker != nil {
		r.webhookWorker.service = service
		r.client.PeriodicJobs().Add(river.NewPeriodicJob(river.PeriodicInterval(3*time.Second), func() (river.JobArgs, *river.InsertOpts) { return gitWebhookOutboxArgs{}, nil }, &river.PeriodicJobOpts{RunOnStart: true}))
	}
}

// EnqueueGitWebhookOutboxTx makes the wake-up visible only after the business transaction commits.
func (r *Runner) EnqueueGitWebhookOutboxTx(ctx context.Context, tx pgx.Tx, ws, key string) error {
	if r.client == nil || r.webhookWorker.service == nil {
		return errors.New("webhook worker unavailable")
	}
	_, err := r.client.InsertTx(ctx, tx, gitWebhookOutboxArgs{WorkspaceID: ws, OutboxID: key}, nil)
	return err
}

// EnqueueGitWebhookTx keeps the River job and its delivery record inseparable.
func (r *Runner) EnqueueGitWebhookTx(ctx context.Context, tx pgx.Tx, workspace, key string) (int64, error) {
	if r.client == nil || r.webhookWorker.service == nil {
		return 0, errors.New("webhook worker unavailable")
	}
	res, err := r.client.InsertTx(ctx, tx, GitWebhookJobArgs{WorkspaceID: workspace, DeliveryID: key}, nil)
	if err != nil {
		return 0, fmt.Errorf("insert webhook job: %w", err)
	}
	return res.Job.ID, nil
}

// BindGitMirrorHandler connects the mirror service before any jobs are consumed.
func (r *Runner) BindGitMirrorHandler(service *delivery.MirrorService) {
	if r.mirrorWorker != nil {
		r.mirrorWorker.service = service
	}
}

// EnqueueGitMirrorTx uses a zero deadline for manual work and a durable timer otherwise.
func (r *Runner) EnqueueGitMirrorTx(ctx context.Context, tx pgx.Tx, t delivery.MirrorTask, at time.Time) error {
	if r.client == nil || r.mirrorWorker.service == nil {
		return errors.New("mirror worker unavailable")
	}
	args := GitMirrorJobArgs(t)
	opts := args.InsertOpts()
	opts.ScheduledAt = at
	if _, err := r.client.InsertTx(ctx, tx, args, &opts); err != nil {
		return fmt.Errorf("insert mirror job: %w", err)
	}
	return nil
}

// BindGitBackupHandler connects the repository service before the pool starts.
func (r *Runner) BindGitBackupHandler(service *delivery.Service) {
	if r.backupWorker != nil {
		r.backupWorker.service = service
	}
}

// EnqueueGitBackupTx keeps the timer and the schedule's operation ID inseparable.
func (r *Runner) EnqueueGitBackupTx(ctx context.Context, tx pgx.Tx, t delivery.BackupTask, at time.Time) error {
	if r.client == nil || r.backupWorker.service == nil {
		return errors.New("repository backup worker unavailable")
	}
	args := GitBackupJobArgs(t)
	opts := args.InsertOpts()
	opts.ScheduledAt = at
	if _, err := r.client.InsertTx(ctx, tx, args, &opts); err != nil {
		return fmt.Errorf("insert backup job: %w", err)
	}
	return nil
}

// BindNotifyDeliveryHandler connects the notification service before the worker pool starts.
func (r *Runner) BindNotifyDeliveryHandler(service *notify.Service) {
	if r.notifyDeliveryWorker != nil {
		r.notifyDeliveryWorker.service = service
	}
}

// EnqueueNotifyDeliveryTx enqueues an external notification channel delivery inside the caller's transaction.
func (r *Runner) EnqueueNotifyDeliveryTx(ctx context.Context, tx pgx.Tx, workspaceID id.WorkspaceID, deliveryID string) error {
	if r.client == nil || r.notifyDeliveryWorker == nil {
		return nil
	}
	if _, err := r.client.InsertTx(ctx, tx, NotifyDeliveryJobArgs{
		WorkspaceID: workspaceID.String(),
		DeliveryID:  deliveryID,
	}, nil); err != nil {
		return fmt.Errorf("insert notify delivery job: %w", err)
	}
	return nil
}
