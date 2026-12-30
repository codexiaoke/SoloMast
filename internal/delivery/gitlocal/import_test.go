package gitlocal

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

func TestImportTransport(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir, err := os.MkdirTemp("/tmp", "sm-gitlocal-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "git.sock")
	listener, err := (&net.ListenConfig{}).Listen(ctx, "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	c := New(socket)
	tr, ok := c.client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("invalid Unix transport")
	}
	// Force a deadline that only the dedicated import transport can outlive.
	tr.ResponseHeaderTimeout = time.Millisecond
	op := id.NewOperation().String()
	repo := delivery.Repository{WorkspaceID: id.NewWorkspace().String(), ID: id.NewRepository()}
	loc, err := delivery.ParseRemoteLocator("git@source.example:team/repo.git")
	if err != nil {
		t.Fatal(err)
	}
	auth := delivery.RemoteAuth{SSHPrivateKey: []byte("private-material"), HostKeyFingerprint: "SHA256:example"}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Millisecond)
		var input ImportRequest
		if e := json.NewDecoder(r.Body).Decode(&input); e != nil || r.Method != "POST" || r.URL.RawQuery != "" || r.Host != "git-local" {
			t.Error("unexpected transport")
		}
		if strings.Contains(fmt.Sprintf("%+v %#v", input, input), "private-material") {
			t.Error("credential in diagnostics")
		}
		switch r.URL.Path {
		case "/v1/imports/probe", importPath(repo) + "stage":
			if string(input.Auth().SSHPrivateKey) != "private-material" || input.SourceURL != loc.RedactedURL() || input.Auth().HostKeyFingerprint != auth.HostKeyFingerprint {
				t.Error("lost transient authentication")
			}
			_, _ = w.Write([]byte("{}"))
		case "/v1/imports/cleanup", importPath(repo) + "publish":
			if input.OperationID != op || input.SourceURL != "" || len(input.PrivateKey) != 0 || input.Token != "" || input.Selection != nil {
				t.Error("unexpected credentials on non-fetch route")
			}
			_, _ = w.Write([]byte("true"))
		default:
			t.Error("unexpected route")
		}
	}))
	_ = server.Listener.Close()
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)
	if _, err = c.ProbeRemote(ctx, loc, auth); err != nil {
		t.Fatal(err)
	}
	if _, err = c.StageImport(ctx, op, repo, loc, delivery.ImportSelection{}, auth); err != nil {
		t.Fatal(err)
	}
	if err = c.PublishStagedImport(ctx, op, repo); err != nil {
		t.Fatal(err)
	}
	if err = c.CleanupStaging(ctx, op); err != nil {
		t.Fatal(err)
	}
	if tr.ResponseHeaderTimeout != time.Millisecond {
		t.Error("ordinary timeout mutated")
	}
}
