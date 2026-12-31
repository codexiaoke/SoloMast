package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestPanelBusyListener(t *testing.T) {
	const host = "panel.example.org"
	ctx := t.Context()
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	addr := ln.Addr().String()
	dir, err := os.MkdirTemp("", "panel-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	sock := filepath.Join(dir, "panel.sock")
	file := filepath.Join(dir, "panel.pem")
	if err := refreshAutoPanel(ctx, file, host, addr, sock); err == nil {
		t.Fatal("an unrelated listener was treated as a gateway")
	}
	var calls atomic.Int32
	stop, err := startPanelGateway(ctx, sock, host, slog.New(slog.NewTextHandler(io.Discard, nil)), func(context.Context) error {
		if calls.Add(1) == 2 {
			return context.DeadlineExceeded
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if err := refreshAutoPanel(ctx, file, "other.example.org", addr, sock); err == nil || calls.Load() != 0 {
		t.Fatal("allowed an order for another host")
	}
	if err := refreshAutoPanel(ctx, file, host, addr, sock); err != nil || calls.Load() != 1 {
		t.Fatalf("busy port did not use the panel gateway: %v", err)
	}
	if err := refreshAutoPanel(ctx, file, host, addr, sock); err == nil || calls.Load() != 2 {
		t.Fatal("gateway failure was ignored")
	}
	if err := refreshAutoPanel(ctx, file, host, "bad-address", sock); err == nil || calls.Load() != 2 {
		t.Fatal("unrelated bind error triggered a gateway order")
	}
}
