package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"solomast/internal/platform/id"
)

func TestClientLoginLinkAndStatus(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("SOLOMAST_CONFIG_DIR", cfgDir)
	t.Setenv("SOLOMAST_DEVICE_SOCKET", filepath.Join(cfgDir, "missing.sock"))

	var out bytes.Buffer
	if err := runLogin(context.Background(), []string{"--panel", "https://panel.solomast.dev/", "--skip-probe"}, &out); err != nil {
		t.Fatalf("runLogin: %v", err)
	}
	if !strings.Contains(out.String(), "https://panel.solomast.dev") {
		t.Fatalf("unexpected login output: %s", out.String())
	}

	projectDir := filepath.Join(t.TempDir(), "my-app")
	nestedDir := filepath.Join(projectDir, "cmd", "server")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}

	projID := id.NewProject().String()
	out.Reset()
	if err := runLink([]string{"--project", projID, "--name", "MyApp", "--dir", projectDir}, &out); err != nil {
		t.Fatalf("runLink: %v", err)
	}

	bound, err := resolveBoundProject(nestedDir)
	if err != nil {
		t.Fatalf("resolveBoundProject: %v", err)
	}
	if bound == nil || bound.ProjectID != projID {
		t.Fatalf("expected nested dir to resolve %s, got %+v", projID, bound)
	}

	out.Reset()
	if err := runStatus(context.Background(), &out); err != nil {
		t.Fatalf("runStatus: %v", err)
	}
	if !strings.Contains(out.String(), "https://panel.solomast.dev") {
		t.Fatalf("expected panel URL in status output: %s", out.String())
	}
}

func TestPreviewRejectsInvalidLifetimesBeforeCallingDaemon(t *testing.T) {
	t.Setenv("SOLOMAST_DEVICE_SOCKET", filepath.Join(t.TempDir(), "unused.sock"))
	for _, ttl := range []string{"-1h", "0s", "59s", "1m1s", "169h"} {
		var out bytes.Buffer
		err := runPreview(t.Context(), []string{"5173", "--ttl", ttl}, &out)
		if err == nil || !strings.Contains(err.Error(), "lifetime") {
			t.Errorf("ttl %s: %v", ttl, err)
		}
	}
}
