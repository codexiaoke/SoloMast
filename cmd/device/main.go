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
	"solomast/internal/hostagent/hostops"
	"solomast/internal/platform/redact"
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "solomast-device: %v\n", err)
		os.Exit(1)
	}
}

func run(parent context.Context) error {
	if len(os.Args) == 2 && os.Args[1] == "console" {
		return hostops.Console(false)
	}
	ctx, stop := signal.NotifyContext(parent, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: redact.ReplaceAttr,
	}))
	mode := hostagent.HostingMode(os.Getenv("SOLOMAST_HOSTING"))
	if mode == "" {
		mode = hostagent.HostingModeRestricted
	}
	if mode != hostagent.HostingModeFull && mode != hostagent.HostingModeRestricted {
		return fmt.Errorf("invalid SOLOMAST_HOSTING")
	}
	policies := hostagent.NewPolicyStore(hostagent.PolicySnapshot{
		HostingMode:   mode,
		RootAccess:    os.Getenv("SOLOMAST_ROOT") == "1" && mode == hostagent.HostingModeFull,
		PrivilegeMode: hostagent.PrivilegePersistent,
		AllowApps:     os.Getenv("SOLOMAST_APPS") == "1",
		AllowTerminal: os.Getenv("SOLOMAST_TERMINAL") == "1",
	})
	daemon := hostagent.NewDaemon(logger, policies)
	return daemon.Run(ctx)
}
