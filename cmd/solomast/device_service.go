package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"solomast/internal/hostagent"
)

func renderSystemdUnit(binaryPath, configDir, socketPath, hostingMode string, systemWide bool) string {
	var b strings.Builder
	b.WriteString("[Unit]\n")
	b.WriteString("Description=SoloMast Headless Device Service\n")
	b.WriteString("After=network-online.target\n")
	b.WriteString("Wants=network-online.target\n\n")
	b.WriteString("[Service]\n")
	b.WriteString("Type=simple\n")
	fmt.Fprintf(&b, "ExecStart=%s\n", binaryPath)
	if configDir != "" {
		fmt.Fprintf(&b, "Environment=SOLOMAST_CONFIG_DIR=%s\n", configDir)
	}
	if socketPath != "" {
		fmt.Fprintf(&b, "Environment=SOLOMAST_DEVICE_SOCKET=%s\n", socketPath)
	}
	if hostingMode != "" {
		fmt.Fprintf(&b, "Environment=SOLOMAST_HOSTING=%s\n", hostingMode)
	}
	b.WriteString("Restart=on-failure\n")
	b.WriteString("RestartSec=5\n")
	b.WriteString("NoNewPrivileges=true\n\n")
	b.WriteString("[Install]\n")
	if systemWide {
		b.WriteString("WantedBy=multi-user.target\n")
	} else {
		b.WriteString("WantedBy=default.target\n")
	}
	return b.String()
}

func resolveDeviceBinary(explicit string) (string, error) {
	if p := strings.TrimSpace(explicit); p != "" {
		return filepath.Abs(p)
	}
	if exe, err := os.Executable(); err == nil {
		sibling := filepath.Join(filepath.Dir(exe), "solomast-device")
		if _, err := os.Stat(sibling); err == nil {
			return sibling, nil
		}
		siblingDev := filepath.Join(filepath.Dir(exe), "device")
		if _, err := os.Stat(siblingDev); err == nil {
			return siblingDev, nil
		}
	}
	if found, err := exec.LookPath("solomast-device"); err == nil {
		return found, nil
	}
	return "", errors.New("solomast-device binary not found; pass --bin <path> or install via deploy/linux-client/install.sh")
}

func systemdUnitPath(systemWide bool) (string, error) {
	if systemWide {
		return "/etc/systemd/system/solomast-device.service", nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "systemd", "user", "solomast-device.service"), nil
}

func runSystemctl(ctx context.Context, systemWide bool, args ...string) error {
	if runtime.GOOS != "linux" {
		return errors.New("systemctl is only available on Linux")
	}
	cmdArgs := args
	if !systemWide {
		cmdArgs = append([]string{"--user"}, args...)
	}
	cmd := exec.CommandContext(ctx, "systemctl", cmdArgs...) //nolint:gosec // G204: Fixed systemctl binary with allowlisted subcommands only.
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s: %w (%s)", strings.Join(cmdArgs, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}

func runDeviceServiceInstall(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("device install", flag.ContinueOnError)
	roleFlag := flags.String("role", string(hostagent.HostRoleDevChannel), "Host role: dev_channel or edge_node")
	hostingFlag := flags.String("hosting", string(hostagent.HostingModeRestricted), "Hosting mode for edge_node: restricted or full")
	binFlag := flags.String("bin", "", "Path to solomast-device binary")
	systemWide := flags.Bool("system", false, "Install as a system-wide systemd unit (requires root)")
	noStart := flags.Bool("no-start", false, "Write unit file without calling systemctl enable --now")
	if err := flags.Parse(args); err != nil {
		return err
	}

	role := hostagent.HostRole(strings.TrimSpace(*roleFlag))
	if role != hostagent.HostRoleDevChannel && role != hostagent.HostRoleEdgeNode {
		return errors.New("role must be dev_channel or edge_node")
	}
	hosting := hostagent.HostingMode(strings.TrimSpace(*hostingFlag))
	if hosting != hostagent.HostingModeRestricted && hosting != hostagent.HostingModeFull {
		return errors.New("hosting must be restricted or full")
	}

	binaryPath, err := resolveDeviceBinary(*binFlag)
	if err != nil {
		return err
	}
	cfgDir, err := clientConfigDir()
	if err != nil {
		return err
	}
	sockPath, err := clientDeviceSocketPath()
	if err != nil {
		return err
	}

	cfg, err := readClientConnection()
	if err != nil {
		return err
	}
	cfg.HostRole = string(role)
	cfg.HostingMode = string(hosting)
	if err := writeClientConnection(cfg); err != nil {
		return err
	}

	unitPath, err := systemdUnitPath(*systemWide)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(unitPath), 0o750); err != nil {
		return fmt.Errorf("create systemd dir: %w", err)
	}
	content := renderSystemdUnit(binaryPath, cfgDir, sockPath, string(hosting), *systemWide)
	if err := os.WriteFile(unitPath, []byte(content), 0o600); err != nil {
		return fmt.Errorf("write systemd unit: %w", err)
	}
	_, _ = fmt.Fprintf(out, "Wrote systemd service unit: %s\n", unitPath)

	if *noStart || runtime.GOOS != "linux" {
		_, _ = fmt.Fprintf(out, "Role configured as %s (%s). Enable later with: systemctl %senable --now solomast-device.service\n",
			role, hosting, map[bool]string{true: "", false: "--user "}[*systemWide])
		return nil
	}

	if err := runSystemctl(ctx, *systemWide, "daemon-reload"); err != nil {
		_, _ = fmt.Fprintf(out, "Note: could not reload systemd automatically (%v). Start manually or run %s.\n", err, binaryPath)
		return nil
	}
	if err := runSystemctl(ctx, *systemWide, "enable", "--now", "solomast-device.service"); err != nil {
		_, _ = fmt.Fprintf(out, "Note: unit written but systemctl enable --now reported: %v\n", err)
		return nil
	}
	_, _ = fmt.Fprintf(out, "solomast-device service enabled and started (role: %s, hosting: %s)\n", role, hosting)
	return nil
}

func runDeviceServiceUninstall(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("device uninstall", flag.ContinueOnError)
	systemWide := flags.Bool("system", false, "Remove system-wide systemd unit")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if runtime.GOOS == "linux" {
		_ = runSystemctl(ctx, *systemWide, "disable", "--now", "solomast-device.service")
	}
	unitPath, err := systemdUnitPath(*systemWide)
	if err != nil {
		return err
	}
	if err := os.Remove(unitPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if runtime.GOOS == "linux" {
		_ = runSystemctl(ctx, *systemWide, "daemon-reload")
	}
	_, _ = fmt.Fprintf(out, "Removed systemd service unit: %s\n", unitPath)
	return nil
}
