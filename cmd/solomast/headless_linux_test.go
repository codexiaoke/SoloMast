package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHeadlessLoginTOFUAndMcpSyncAndSystemdUnit(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfgDir := filepath.Join(home, ".config", "solomast")
	t.Setenv("SOLOMAST_CONFIG_DIR", cfgDir)
	t.Setenv("SOLOMAST_DEVICE_SOCKET", filepath.Join(cfgDir, "device.sock"))

	// 1. Self-signed HTTPS panel test server verifying TOFU fingerprint handshake.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/health" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok","version":"0.1.0-test"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	// Untrusted self-signed cert must fail first and display its SHA-256 fingerprint.
	var out bytes.Buffer
	err := runLogin(context.Background(), []string{"--panel", srv.URL}, &out)
	if err == nil {
		t.Fatalf("expected untrusted self-signed cert login to require TOFU confirmation")
	}
	if !strings.Contains(out.String(), "SHA-256:") {
		t.Fatalf("expected fingerprint prompt in output, got:\n%s", out.String())
	}

	// Wrong fingerprint must be rejected.
	out.Reset()
	err = runLogin(context.Background(), []string{"--panel", srv.URL, "--fingerprint", "00:11:22:33"}, &out)
	if err == nil {
		t.Fatalf("expected mismatched fingerprint to be rejected")
	}

	// Explicit --trust-self-signed pins the leaf fingerprint and saves connection.json.
	out.Reset()
	if err := runLogin(context.Background(), []string{"--panel", srv.URL, "--trust-self-signed"}, &out); err != nil {
		t.Fatalf("login with --trust-self-signed failed: %v\noutput: %s", err, out.String())
	}
	cfg, err := readClientConnection()
	if err != nil {
		t.Fatalf("readClientConnection: %v", err)
	}
	if cfg.PanelURL != srv.URL || len(cfg.TrustedFingerprints) == 0 {
		t.Fatalf("expected persisted panel URL and TOFU fingerprint, got %+v", cfg)
	}

	// 2. Headless MCP config sync across Codex, Claude Code, and Gemini with backups.
	for _, rel := range []string{".codex", ".claude", ".gemini"} {
		if err := os.MkdirAll(filepath.Join(home, rel), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte("model = \"gpt-5\"\n"), 0o600); err != nil {
		t.Fatalf("seed codex toml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"theme":"dark"}`), 0o600); err != nil {
		t.Fatalf("seed claude json: %v", err)
	}

	out.Reset()
	if err := syncAgentMCP("all", "https://panel.test/mcp", "sm_agt_headless_test", false, &out); err != nil {
		t.Fatalf("syncAgentMCP: %v", err)
	}

	codexData, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	if err != nil {
		t.Fatalf("read codex config: %v", err)
	}
	if !strings.Contains(string(codexData), `model = "gpt-5"`) || !strings.Contains(string(codexData), `url = "https://panel.test/mcp"`) {
		t.Fatalf("unexpected codex config:\n%s", codexData)
	}

	claudeRaw, err := os.ReadFile(filepath.Join(home, ".claude.json"))
	if err != nil {
		t.Fatalf("read claude json: %v", err)
	}
	var claudeDoc map[string]any
	if err := json.Unmarshal(claudeRaw, &claudeDoc); err != nil {
		t.Fatalf("parse claude json: %v", err)
	}
	if claudeDoc["theme"] != "dark" {
		t.Fatalf("expected claude theme preserved, got %+v", claudeDoc)
	}

	// 3. Linux systemd --user unit generation via `solomast device install --no-start`.
	fakeBin := filepath.Join(home, "solomast-device")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake device bin: %v", err)
	}
	out.Reset()
	if err := runDeviceServiceInstall(context.Background(), []string{
		"--role", "edge_node",
		"--hosting", "restricted",
		"--bin", fakeBin,
		"--no-start",
	}, &out); err != nil {
		t.Fatalf("runDeviceServiceInstall: %v", err)
	}

	unitFile := filepath.Join(home, ".config", "systemd", "user", "solomast-device.service")
	unitBytes, err := os.ReadFile(unitFile)
	if err != nil {
		t.Fatalf("read generated unit: %v", err)
	}
	unitText := string(unitBytes)
	if !strings.Contains(unitText, "ExecStart="+fakeBin) || !strings.Contains(unitText, "NoNewPrivileges=true") {
		t.Fatalf("unexpected systemd unit content:\n%s", unitText)
	}
}
