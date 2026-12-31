package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"solomast/internal/hostagent"
)

func printGateway(out io.Writer, status hostagent.LocalControlStatus) {
	if status.HostRole != hostagent.HostRoleEdgeNode || status.GatewayConnected == nil {
		return
	}
	state := "disconnected"
	if !status.Paired {
		state = "not paired (run solomast device pair)"
	} else if *status.GatewayConnected {
		state = "connected"
	}
	_, _ = fmt.Fprintln(out, "Gateway:", state)
}

func runDevicePair(ctx context.Context, args []string, c *cliIO) error {
	stdin := len(args) == 1 && args[0] == "--stdin"
	if !stdin && (len(args) != 0 || !c.interactive) {
		return errors.New("usage: solomast device pair [--stdin] (use --stdin for non-interactive input)")
	}
	cfg, err := readClientConnection()
	if err != nil {
		return err
	}
	if cfg.PanelURL == "" || cfg.HostRole != string(hostagent.HostRoleEdgeNode) {
		return errors.New("configure a panel and select edge_node before pairing")
	}
	var code string
	if stdin {
		raw, err := io.ReadAll(io.LimitReader(c.in, 4097))
		if err != nil || len(raw) > 4096 {
			return errors.New("cannot read invitation or input exceeds 4096 bytes")
		}
		code = strings.TrimSpace(string(raw))
	} else {
		code, err = c.promptSecret("输入面板生成的一次性设备接入码")
		if err != nil {
			return err
		}
	}
	gateway, err := hostagent.InvitationGateway(code, cfg.PanelURL)
	if err != nil {
		return err
	}
	if !stdin {
		ok, err := c.promptConfirm(fmt.Sprintf("确认接入设备网关 %s，托管范围为 %s？", gateway, cfg.HostingMode), false)
		if err != nil {
			return err
		}
		if !ok {
			return errInteractiveCanceled
		}
	}

	status, err := callLocalDaemon(ctx, http.MethodPost, "/v1/pair", map[string]string{"code": code}, nil)
	if err != nil {
		return errors.New("cannot reach the local device service, check solomast device status")
	}
	switch status {
	case http.StatusOK:
		_, _ = fmt.Fprintln(c.out, "Device paired. Run solomast device status to check the gateway connection.")
		return nil
	case http.StatusConflict:
		return errors.New("device is already paired, pairing in progress, or edge_node is disabled")
	case http.StatusNotFound:
		return errors.New("pairing unavailable, update and restart the Linux client service")
	case http.StatusBadRequest:
		return errors.New("invalid invitation or gateway does not match the configured panel")
	case http.StatusBadGateway:
		return errors.New("pairing declined or gateway unreachable, check the address and invitation expiry")
	default:
		return errors.New("could not save the device identity, check the local configuration directory")
	}
}

// applyDeviceChange tolerates a stopped daemon because the CLI persists the new policy first.
func applyDeviceChange(ctx context.Context, path string, body map[string]any) error {
	socket, err := clientDeviceSocketPath()
	if err != nil {
		return err
	}
	var status int
	if _, err = os.Stat(socket); err == nil {
		status, err = callLocalDaemon(ctx, http.MethodPost, path, body, nil)
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
		if path == "/v1/emergency/unbind" {
			dir, err := clientConfigDir()
			if err != nil {
				return err
			}
			grantErr := os.RemoveAll(filepath.Join(dir, "device-state", "network-grants"))
			if err := os.Remove(filepath.Join(dir, "device-state", "identity.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remove device identity: %w", err)
			}
			if grantErr != nil {
				return fmt.Errorf("remove network grants: %w", grantErr)
			}
		}
		return nil
	}
	if err != nil || status != http.StatusOK {
		return errors.New("configuration saved but the device service did not confirm the change")
	}
	return nil
}
