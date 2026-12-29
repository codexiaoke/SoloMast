package hostagent

import (
	"context"
	"log/slog"
)

// Daemon coordinates the mTLS panel connection, local policy enforcement,
// tunnels, and execution runtimes on a managed host or personal computer.
type Daemon struct {
	logger   *slog.Logger
	policies *PolicyStore
}

// NewDaemon constructs a hostagent Daemon with explicit dependencies.
func NewDaemon(logger *slog.Logger, policies *PolicyStore) *Daemon {
	return &Daemon{logger: logger, policies: policies}
}

// Run blocks until ctx is canceled; mTLS transport and tunnel loops land in M3.
func (d *Daemon) Run(ctx context.Context) error {
	snap := d.policies.Load()
	d.logger.Info("hostagent daemon ready",
		"hosting_mode", snap.HostingMode,
		"privilege_mode", snap.PrivilegeMode,
	)
	<-ctx.Done()
	return nil
}
