package worker

import (
	"context"
	"errors"
	"time"

	"github.com/riverqueue/river"
)

type metricRetentionArgs struct{}

func (metricRetentionArgs) Kind() string { return "devices.expire_metrics" }

type metricRetentionWorker struct {
	river.WorkerDefaults[metricRetentionArgs]
	expire func(context.Context) error
}

func (w *metricRetentionWorker) Work(ctx context.Context, _ *river.Job[metricRetentionArgs]) error {
	if w.expire == nil {
		return errors.New("metric store unavailable")
	}
	return w.expire(ctx)
}

// BindMetricRetention schedules cleanup independently of device connectivity and dashboard traffic.
func (r *Runner) BindMetricRetention(expire func(context.Context) error) {
	r.retentionWorker.expire = expire
	r.client.PeriodicJobs().Add(river.NewPeriodicJob(river.PeriodicInterval(10*time.Minute), func() (river.JobArgs, *river.InsertOpts) {
		return metricRetentionArgs{}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByPeriod: 10 * time.Minute}}
	}, &river.PeriodicJobOpts{RunOnStart: true}))
}
