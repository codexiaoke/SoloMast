// Package worker registers River background job workers and enforces per-kind
// concurrency limits so heavy tasks never starve approvals or audit writes.
package worker

import "context"

// Runner coordinates background job processing lifecycle alongside the panel HTTP server.
type Runner struct{}

// New constructs a background worker coordinator scaffold (River job handlers land in M1+).
func New() *Runner { return &Runner{} }

// Start blocks until ctx is canceled.
func (r *Runner) Start(ctx context.Context) error {
	<-ctx.Done()
	return nil
}
