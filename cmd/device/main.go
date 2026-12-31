// Command device runs the unprivileged SoloMast host background service.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"golang.org/x/sync/errgroup"

	"solomast/internal/hostagent"
	"solomast/internal/hostagent/hostops"
	"solomast/internal/platform/redact"
)

const deviceVersion = "0.1.0-dev"

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "solomast-device: %v\n", err)
		os.Exit(1)
	}
}

func resolveLocalConfigDir() string {
	if custom := os.Getenv("SOLOMAST_CONFIG_DIR"); custom != "" {
		return custom
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "solomast")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "solomast")
}

func resolveSocketPath(configDir string) string {
	if custom := os.Getenv("SOLOMAST_DEVICE_SOCKET"); custom != "" {
		return custom
	}
	if configDir == "" {
		return ""
	}
	return filepath.Join(configDir, "device.sock")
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

	priv := hostagent.PrivilegeNone
	if os.Getenv("SOLOMAST_PRIVILEGE") == string(hostagent.PrivilegePersistent) || os.Getenv("STATE_DIRECTORY") != "" {
		priv = hostagent.PrivilegePersistent
	}

	policies := hostagent.NewPolicyStore(hostagent.PolicySnapshot{
		HostingMode:   mode,
		RootAccess:    os.Getenv("SOLOMAST_ROOT") == "1" && mode == hostagent.HostingModeFull,
		PrivilegeMode: priv,
		AllowApps:     os.Getenv("SOLOMAST_APPS") == "1",
		AllowTerminal: os.Getenv("SOLOMAST_TERMINAL") == "1",
	})

	configDir := resolveLocalConfigDir()
	stateDir := os.Getenv("STATE_DIRECTORY")
	initialRole := hostagent.HostRoleDevChannel
	if stateDir != "" {
		initialRole = hostagent.HostRoleEdgeNode
	} else if configDir != "" {
		stateDir = filepath.Join(configDir, "device-state")
	}

	localCtl := hostagent.NewLocalControlServer(
		logger,
		policies,
		resolveSocketPath(configDir),
		stateDir,
		deviceVersion,
		initialRole,
	)

	group, gctx := errgroup.WithContext(ctx)
	group.Go(func() error {
		return localCtl.Serve(gctx)
	})
	if os.Getenv("STATE_DIRECTORY") != "" {
		daemon := hostagent.NewDaemon(logger, policies)
		group.Go(func() error {
			return daemon.Run(gctx)
		})
	}
	return group.Wait()
}
