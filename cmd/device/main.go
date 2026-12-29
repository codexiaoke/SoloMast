// Command device runs the unprivileged SoloMast host background service.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"solomast/internal/hostagent"
	"solomast/internal/platform/redact"
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "solomast-device: %v\n", err)
		os.Exit(1)
	}
}

func run(parent context.Context) error {
	ctx, stop := signal.NotifyContext(parent, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: redact.ReplaceAttr,
	}))
	policies := hostagent.NewPolicyStore(hostagent.PolicySnapshot{
		HostingMode:   hostagent.HostingModeRestricted,
		PrivilegeMode: hostagent.PrivilegeNone,
	})
	daemon := hostagent.NewDaemon(logger, policies)
	return daemon.Run(ctx)
}
