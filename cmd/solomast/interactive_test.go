package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"solomast/internal/platform/id"
)

func TestInteractiveInitWizardWithTOFUAndMCP(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfgDir := filepath.Join(home, ".config", "solomast")
	t.Setenv("SOLOMAST_CONFIG_DIR", cfgDir)
	t.Setenv("SOLOMAST_DEVICE_SOCKET", filepath.Join(cfgDir, "missing.sock"))

	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o750); err != nil {
		t.Fatalf("mkdir .codex: %v", err)
	}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/health" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok","version":"0.1.0-interactive"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	// Simulated interactive session:
	// 1. Enter panel URL
	// 2. Confirm self-signed TOFU fingerprint: y
	// 3. Select host role 2 (dev_channel)
	// 4. Sync Skill: y
	// 5. Sync MCP: y
	// 6. Target agent: 2 (codex)
	// 7. MCP endpoint: Enter (default <panel>/mcp)
	// 8. Credential mode: 1 (env var SOLOMAST_AGENT_TOKEN)
	// 9. If running on Linux, decline systemd install: n
	input := strings.Join([]string{
		srv.URL,
		"y",
		"2",
		"y",
		"y",
		"2",
		"",
		"1",
		"n",
		"",
	}, "\n")

	var out bytes.Buffer
	ioCtx := newCLIIO(strings.NewReader(input), &out, &out, true)
	if err := runWithIO(context.Background(), []string{"init"}, true, ioCtx); err != nil {
		t.Fatalf("interactive init failed: %v\noutput:\n%s", err, out.String())
	}

	cfg, err := readClientConnection()
	if err != nil {
		t.Fatalf("readClientConnection: %v", err)
	}
	if cfg.PanelURL != srv.URL {
		t.Fatalf("expected panel %q, got %q", srv.URL, cfg.PanelURL)
	}
	if cfg.HostRole != "dev_channel" {
		t.Fatalf("expected host role dev_channel, got %q", cfg.HostRole)
	}
	if len(cfg.TrustedFingerprints) == 0 {
		t.Fatalf("expected pinned TOFU fingerprint in connection config")
	}

	codexCfg, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	if err != nil {
		t.Fatalf("read codex config: %v", err)
	}
	if !strings.Contains(string(codexCfg), srv.URL+"/mcp") {
		t.Fatalf("expected MCP endpoint in codex config, got:\n%s", codexCfg)
	}
	if !strings.Contains(string(codexCfg), `bearer_token_env_var = "SOLOMAST_AGENT_TOKEN"`) {
		t.Fatalf("expected env var credential reference in codex config, got:\n%s", codexCfg)
	}
}

func TestInteractiveMainMenuAndNonInteractiveSafety(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfgDir := filepath.Join(home, ".config", "solomast")
	t.Setenv("SOLOMAST_CONFIG_DIR", cfgDir)
	t.Setenv("SOLOMAST_DEVICE_SOCKET", filepath.Join(cfgDir, "missing.sock"))

	// Non-interactive no-arg call must print usage immediately and never block.
	var nonInteractiveOut bytes.Buffer
	nonInteractiveIO := newCLIIO(strings.NewReader(""), &nonInteractiveOut, &nonInteractiveOut, false)
	if err := runWithIO(context.Background(), nil, false, nonInteractiveIO); err != nil {
		t.Fatalf("non-interactive no-arg failed: %v", err)
	}
	if !strings.Contains(nonInteractiveOut.String(), "Usage: solomast") {
		t.Fatalf("expected usage in non-interactive mode, got:\n%s", nonInteractiveOut.String())
	}

	// Non-interactive login without --panel must fail fast instead of prompting.
	nonInteractiveOut.Reset()
	if err := runWithIO(context.Background(), []string{"login"}, false, nonInteractiveIO); err == nil {
		t.Fatalf("expected non-interactive login without --panel to fail")
	}

	// Non-interactive init one-shot setup must complete without prompts.
	nonInteractiveOut.Reset()
	if err := runWithIO(context.Background(), []string{
		"init",
		"--panel", "http://127.0.0.1:8080",
		"--skip-probe",
		"--role", "dev_channel",
		"--sync-skill=false",
	}, false, nonInteractiveIO); err != nil {
		t.Fatalf("non-interactive init failed: %v\noutput:\n%s", err, nonInteractiveOut.String())
	}

	// Interactive main menu: switch role to edge_node (3 -> 3), bind a project (6), then quit (8).
	projDir := filepath.Join(home, "demo-project")
	if err := os.MkdirAll(projDir, 0o750); err != nil {
		t.Fatalf("mkdir demo-project: %v", err)
	}
	projID := id.NewProject().String()

	menuInput := strings.Join([]string{
		"3", // switch host role
		"3", // edge_node
		"6", // link directory
		projDir,
		projID,
		"DemoProject",
		"8", // quit
		"",
	}, "\n")

	var menuOut bytes.Buffer
	menuIO := newCLIIO(strings.NewReader(menuInput), &menuOut, &menuOut, true)
	if err := runWithIO(context.Background(), nil, false, menuIO); err != nil {
		t.Fatalf("interactive menu failed: %v\noutput:\n%s", err, menuOut.String())
	}

	cfg, err := readClientConnection()
	if err != nil {
		t.Fatalf("readClientConnection: %v", err)
	}
	if cfg.HostRole != "edge_node" {
		t.Fatalf("expected edge_node after menu action, got %q", cfg.HostRole)
	}
	bound, err := resolveBoundProject(projDir)
	if err != nil {
		t.Fatalf("resolveBoundProject: %v", err)
	}
	if bound == nil || bound.ProjectID != projID || bound.ProjectName != "DemoProject" {
		t.Fatalf("expected bound project %s, got %+v", projID, bound)
	}
}

func TestExtractGlobalModeFlags(t *testing.T) {
	cleaned, interactive, nonInteractive := extractGlobalModeFlags([]string{"login", "--non-interactive", "--panel", "http://127.0.0.1:8080"})
	if interactive || !nonInteractive {
		t.Fatalf("expected nonInteractive=true, interactive=false")
	}
	if strings.Join(cleaned, " ") != "login --panel http://127.0.0.1:8080" {
		t.Fatalf("unexpected cleaned args: %v", cleaned)
	}

	cleaned, interactive, nonInteractive = extractGlobalModeFlags([]string{"-i", "agent", "sync"})
	if !interactive || nonInteractive {
		t.Fatalf("expected interactive=true, nonInteractive=false")
	}
	if strings.Join(cleaned, " ") != "agent sync" {
		t.Fatalf("unexpected cleaned args: %v", cleaned)
	}
}
