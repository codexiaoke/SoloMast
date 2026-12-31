package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
)

func TestDevicePairCLI(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "sm-pair-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	socket := filepath.Join(dir, "device.sock")
	t.Setenv("SOLOMAST_CONFIG_DIR", dir)
	t.Setenv("SOLOMAST_DEVICE_SOCKET", socket)
	if err := writeClientConnection(cliConnectionConfig{HostRole: "edge_node", PanelURL: "https://panel.test", HostingMode: "restricted"}); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(proto.Invitation{Address: "panel.test:18443", Token: strings.Repeat("x", 43), Workspace: id.NewWorkspace().String()})
	if err != nil {
		t.Fatal(err)
	}
	code := base64.RawURLEncoding.EncodeToString(raw)
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if r.Method != "POST" || r.URL.Path != "/v1/pair" || json.NewDecoder(r.Body).Decode(&body) != nil || body["code"] != code {
			t.Error("invalid local pairing request")
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(200)
	})}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	defer func() {
		_ = srv.Close()
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	}()
	for _, tt := range []struct {
		name            string
		args            []string
		input           string
		interactive, ok bool
	}{
		{"pipe", []string{"--stdin"}, code + "\n", false, true},
		{"confirm", nil, code + "\ny\n", true, true},
		{"decline", nil, code + "\nn\n", true, false},
		{"no implicit pipe", nil, code, false, false},
		{"no argument", []string{code}, "", false, false},
		{"bounded", []string{"--stdin"}, strings.Repeat("x", 4097), false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			err := runWithIO(t.Context(), append([]string{"device", "pair"}, tt.args...), false, newCLIIO(strings.NewReader(tt.input), &output, nil, tt.interactive))
			if (err == nil) != tt.ok || strings.Contains(output.String(), code) || (err != nil && strings.Contains(err.Error(), code)) {
				t.Fatal("unexpected pairing result or leaked invitation")
			}
			if tt.interactive && (!strings.Contains(output.String(), "panel.test:18443") || !strings.Contains(output.String(), "restricted")) {
				t.Fatal("missing confirmation details")
			}
		})
	}
}

func TestOfflineDeviceUnbind(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SOLOMAST_CONFIG_DIR", dir)
	t.Setenv("SOLOMAST_DEVICE_SOCKET", filepath.Join(dir, "missing.sock"))
	state := filepath.Join(dir, "device-state")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	grants := filepath.Join(state, "network-grants")
	if err := os.Mkdir(grants, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(state, "identity.json")
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := runDeviceWithIO(t.Context(), []string{"unbind"}, newCLIIO(nil, nil, nil, false)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(grants); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("offline grants survived unbind")
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("offline identity survived unbind")
	}
}
