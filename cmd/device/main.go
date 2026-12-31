// Command device runs the unprivileged SoloMast host background service.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"golang.org/x/sync/errgroup"

	"solomast/internal/hostagent"
	"solomast/internal/hostagent/hostops"
	"solomast/internal/platform/redact"
)

const deviceVersion = "0.1.0-dev"

type persistedHostConfig struct {
	TrustedFingerprints map[string]string `json:"trustedFingerprints"`
	PanelURL            string            `json:"panelUrl"`
	HostRole            string            `json:"hostRole"`
	HostingMode         string            `json:"hostingMode"`
	RemotePaused        bool              `json:"remotePaused"`
}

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

func loadPersistedHostConfig(configDir string) persistedHostConfig {
	if configDir == "" {
		return persistedHostConfig{}
	}
	raw, err := os.ReadFile(filepath.Join(configDir, "connection.json")) //nolint:gosec // G304: Path is scoped to the user-owned SoloMast config dir.
	if err != nil {
		return persistedHostConfig{}
	}
	var cfg persistedHostConfig
	_ = json.Unmarshal(raw, &cfg)
	return cfg
}

func run(parent context.Context) error {
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "version", "--version", "-v":
			fmt.Printf("solomast-device %s\n", deviceVersion)
			return nil
		case "check-invitation":
			gateway, err := hostagent.InstallerGateway(os.Stdin)
			if err != nil {
				return err
			}
			fmt.Println(gateway)
			return nil
		case "check-identity":
			summary, err := hostagent.IdentitySummary(os.Stdin)
			if err != nil {
				return err
			}
			fmt.Println(summary)
			return nil
		case "console":
			return hostops.Console(false)
		}
	}

	ctx, stop := signal.NotifyContext(parent, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: redact.ReplaceAttr,
	}))

	configDir := resolveLocalConfigDir()
	persisted := loadPersistedHostConfig(configDir)

	mode := hostagent.HostingMode(os.Getenv("SOLOMAST_HOSTING"))
	if mode == "" && persisted.HostingMode != "" {
		mode = hostagent.HostingMode(persisted.HostingMode)
	}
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
		RemotePaused:  persisted.RemotePaused,
		RootAccess:    os.Getenv("SOLOMAST_ROOT") == "1" && mode == hostagent.HostingModeFull,
		PrivilegeMode: priv,
		AllowApps:     os.Getenv("SOLOMAST_APPS") == "1",
		AllowTerminal: os.Getenv("SOLOMAST_TERMINAL") == "1",
	})

	stateDir := os.Getenv("STATE_DIRECTORY")
	initialRole := hostagent.HostRoleDevChannel
	if persisted.HostRole == string(hostagent.HostRoleEdgeNode) ||
		persisted.HostRole == string(hostagent.HostRoleDevChannel) ||
		persisted.HostRole == string(hostagent.HostRoleClientOnly) {
		initialRole = hostagent.HostRole(persisted.HostRole)
	}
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
	localCtl.SetPanelPinLookup(func(authority string) string {
		return loadPersistedHostConfig(configDir).TrustedFingerprints[authority]
	})
	if persisted.PanelURL != "" {
		localCtl.SetInitialPanelURL(persisted.PanelURL)
	}

	group, gctx := errgroup.WithContext(ctx)
	if runtime.GOOS == "linux" && os.Getenv("STATE_DIRECTORY") == "" && stateDir != "" {
		localCtl.EnableEdge()
		group.Go(func() error { return localCtl.RunEdge(gctx) })
	}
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
