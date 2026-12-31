package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"solomast/internal/platform/crypto"

	"solomast/sdk/config"
)

func TestConfigPull(t *testing.T) {
	version := strings.Repeat("a", 64)
	var actions []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]string
		if r.Header.Get("Authorization") != "Bearer test" || json.NewDecoder(r.Body).Decode(&req) != nil {
			w.WriteHeader(401)
			return
		}
		actions = append(actions, req["action"])
		_ = json.NewEncoder(w).Encode(config.Snapshot{Version: version, Unchanged: req["version"] == version, PollSeconds: 10, Files: []config.Item{
			{Name: "PORT", Format: "variable", Content: "9000"}, {Name: "app.yml", Format: "yaml", Content: "password: ${secret.cache}"},
		}})
	}))
	defer srv.Close()
	t.Setenv("SOLOMAST_CONFIG_DIR", t.TempDir())
	if err := writeClientConnection(cliConnectionConfig{TrustedFingerprints: map[string]string{
		srv.Listener.Addr().String(): crypto.LeafFingerprint(srv.Certificate().Raw),
	}}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SOLOMAST_CONFIG_URL", srv.URL+"/config-runtime")
	t.Setenv("SOLOMAST_CONFIG_TOKEN", "test")
	base := t.TempDir()
	out := filepath.Join(base, "release")
	bindings := filepath.Join(base, "bindings")
	if err := os.WriteFile(bindings, []byte(`{"secret.cache":"local-test"}`), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"config", "pull", "--out", out}
	if err := run(t.Context(), args); err == nil {
		t.Fatal("missing binding was accepted")
	}
	args = append(args, "--bindings", bindings)
	if err := run(t.Context(), args); err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), args); err == nil {
		t.Fatal("previous release overwritten")
	}
	for path, want := range map[string]string{"files/app.yml": "password: local-test", "variables.env": "PORT=9000\n", "version": version + "\n"} {
		got, err := os.ReadFile(filepath.Join(out, path))
		if err != nil || string(got) != want {
			t.Fatal(path, err)
		}
	}
	if strings.Join(actions, ",") != "pull,failed,pull,written,pull,failed" {
		t.Fatal(actions)
	}
}
