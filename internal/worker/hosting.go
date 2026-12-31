package worker

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"solomast/internal/ingress"
	"solomast/internal/platform/id"
)

type renewArgs struct {
	Workspace string    `json:"workspaceId"`
	Site      string    `json:"siteId"`
	Due       time.Time `json:"due"`
}

func (renewArgs) Kind() string { return "ingress.renew" }

type renewWorker struct {
	river.WorkerDefaults[renewArgs]
	service *ingress.Service
}

func (w *renewWorker) Timeout(*river.Job[renewArgs]) time.Duration { return 5 * time.Minute }
func (w *renewWorker) Work(ctx context.Context, job *river.Job[renewArgs]) error {
	ws, err := id.ParseWorkspace(job.Args.Workspace)
	if err != nil || !id.ValidHosting(job.Args.Site) || w.service == nil {
		return river.JobCancel(errors.New("invalid certificate renewal"))
	}
	if err = w.service.RenewDue(ctx, ws, job.Args.Site, job.Args.Due); err != nil {
		// An offline device or a busy gateway should not permanently lose its renewal.
		return river.JobSnooze(30 * time.Minute)
	}
	return nil
}

// BindHosting connects the job handler before the queue starts.
func (r *Runner) BindHosting(s *ingress.Service) { r.renewWorker.service = s }

// EnqueueRenewalTx commits the timer together with the device acknowledgement.
func (r *Runner) EnqueueRenewalTx(ctx context.Context, tx pgx.Tx, ws, site string, due time.Time) error {
	_, err := r.client.InsertTx(ctx, tx, renewArgs{Workspace: ws, Site: site, Due: due}, &river.InsertOpts{ScheduledAt: due})
	return err
}
