//go:build darwin || windows

package helper

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"time"

	"solomast/internal/platform/meshspec"
)

func (s *meshService) runCore(ctx context.Context, g meshspec.Grant, req meshspec.TunnelRequest, ready func(string) bool) {
	check, status := meshspec.InspectInterfaces(g)
	if status != meshspec.TunnelReady {
		return
	}
	dir, err := os.MkdirTemp(filepath.Join(s.base, "private"), "run-")
	if err != nil {
		return
	}
	defer func() { _ = os.RemoveAll(dir) }()
	raw, err := g.Config(true, req.P2P)
	cfg := filepath.Join(dir, "network.toml")
	if err != nil || os.WriteFile(cfg, raw, 0600) != nil {
		return
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	// This IPv4 portal cannot be reached from its IPv6-only allowlist. Never delegate management to the user.
	args := []string{"--state-dir", dir, "--disable-env-parsing", "--rpc-portal", addr, "--rpc-portal-whitelist", "::1/128", "-c", cfg}
	cmd := s.coreCommand(ctx, dir, args)
	if cmd == nil {
		return
	}
	cmd.Env = g.RelayEnvironment(cmd.Env, false)
	if cmd.Start() != nil {
		return
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	defer func() { _ = cmd.Process.Kill(); <-done }()
	release, err := bindCoreLifetime(cmd.Process)
	if err != nil {
		return
	}
	defer release()
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	timeout := time.NewTimer(6 * time.Second)
	defer timeout.Stop()
	name := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-timeout.C:
			return
		case <-tick.C:
			if _, ok := s.approved(req); !ok {
				return
			}
			current := check.Ready()
			if name != "" {
				if name != current {
					return
				}
				continue
			}
			if current != "" {
				_ = os.Remove(cfg)
				if !ready(current) {
					return
				}
				name = current
				timeout.Stop()
				tick.Reset(time.Second)
			}
		}
	}
}
