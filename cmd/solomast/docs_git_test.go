package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"solomast/internal/platform/crypto"

	"github.com/google/go-cmp/cmp"
	"solomast/internal/platform/id"
	"solomast/internal/projects"
)

type docsTransport struct {
	t          *testing.T
	registered bool
	last       projects.DocumentHeader
	writes     []projects.DocumentChange
}

func (m *docsTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	defer func() { _ = req.Body.Close() }()
	var rpc struct {
		Params struct {
			Name      string
			Arguments projects.DocumentChange
		}
	}
	if err := json.NewDecoder(req.Body).Decode(&rpc); err != nil {
		return nil, err
	}
	var result any
	switch rpc.Params.Name {
	case "solomast_read_documents":
		items := []projects.DocumentHeader{}
		if m.last.ID != "" {
			items = append(items, m.last)
		}
		repos := []string{}
		if m.registered {
			repos = append(repos, "example.org/team/spec")
		}
		result = map[string]any{"items": items, "repositories": repos, "canWrite": true}
	case "solomast_save_document":
		m.writes = append(m.writes, rpc.Params.Arguments)
		result = map[string]any{}
	default:
		m.t.Fatalf("unexpected tool: %s", rpc.Params.Name)
	}
	b, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	reply, err := json.Marshal(map[string]any{"result": map[string]any{"content": []map[string]string{{"text": string(b)}}}})
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(reply)))}, nil
}

func TestDocsSyncUsesCommittedFiles(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("GIT_DIR", root+"/.git")
	t.Setenv("GIT_WORK_TREE", root)
	t.Setenv("GIT_INDEX_FILE", root+"/.git/index")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	ctx := t.Context()
	git := func(args ...string) string {
		t.Helper()
		s, err := gitOutput(ctx, 4096, args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(s)
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	commit := func() string {
		t.Helper()
		git("add", "-A")
		git("-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false", "commit", "-qm", "Change docs")
		return git("rev-parse", "HEAD")
	}
	git("init", "-q")
	git("remote", "add", "origin", "git@example.org:team/spec.git")
	if err := os.MkdirAll("docs/plan", 0700); err != nil {
		t.Fatal(err)
	}
	const name = "docs/plan/PRD.md"
	write(name, "# Plan\n\nOriginal")
	write("other.md", "private")
	if err := os.Symlink("../../other.md", "docs/plan/link.md"); err != nil {
		t.Fatal(err)
	}
	first := commit()
	write(name, "dirty")
	write("docs/draft.md", "untracked")
	mock := &docsTransport{t: t}
	client := docsClient{client: &http.Client{Transport: mock}, endpoint: "http://localhost/mcp", project: id.NewProject().String()}
	if err := client.sync(ctx); err == nil || len(mock.writes) != 0 {
		t.Fatal("unregistered origin allowed")
	}
	mock.registered = true
	syncDocs := func(paths ...string) {
		t.Helper()
		mock.writes = nil
		if err := client.sync(ctx); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, change := range mock.writes {
			got = append(got, change.Path)
		}
		if diff := cmp.Diff(paths, got); diff != "" {
			t.Fatal(diff)
		}
	}
	syncDocs(name)
	change := mock.writes[0]
	if change.Markdown == nil || *change.Markdown != "# Plan\n\nOriginal" || change.Commit != first || change.Title != "Plan" {
		t.Fatalf("wrong snapshot: %+v", change)
	}
	mock.last = projects.DocumentHeader{ID: id.NewDocument(), Path: name, Version: 1, Commit: first, Repository: change.Repository}
	syncDocs()
	t.Run("saved panel certificate", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/mcp" || r.Header.Get("Authorization") != "Bearer test" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = io.WriteString(w, `{"result":{"content":[{"text":"{}"}]}}`)
		}))
		defer srv.Close()
		t.Setenv("SOLOMAST_CONFIG_DIR", t.TempDir())
		t.Setenv("SOLOMAST_AGENT_TOKEN", "test")
		t.Setenv("SOLOMAST_MCP_URL", "")
		cfg := cliConnectionConfig{PanelURL: srv.URL, TrustedFingerprints: map[string]string{
			srv.Listener.Addr().String(): crypto.LeafFingerprint(srv.Certificate().Raw),
		}}
		for _, matched := range []bool{true, false} {
			if !matched {
				cfg.TrustedFingerprints[srv.Listener.Addr().String()] = strings.Repeat("00:", 31) + "00"
			}
			if err := writeClientConnection(cfg); err != nil {
				t.Fatal(err)
			}
			err := runDocs(t.Context(), []string{"sync", "--project", client.project})
			want := "origin is not registered"
			if !matched {
				want = "fingerprint mismatch"
			}
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("expected %q, got %v", want, err)
			}
		}
	})
	for _, file := range []string{"docs/draft.md", name} {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
	removed := commit()
	syncDocs("")
	if c := mock.writes[0]; c.Status != "archived" || c.BaseVersion != 1 || c.Commit != removed || c.Markdown != nil {
		t.Fatal("expected archival")
	}
	mock.last.Commit, mock.last.Version, mock.last.Status = removed, 2, "archived"
	write(name, "# Restored")
	restored := commit()
	syncDocs(name)
	if c := mock.writes[0]; c.Status != "draft" || c.BaseVersion != 2 || c.Commit != restored {
		t.Fatal("expected restoration")
	}
	mock.last.Commit, mock.last.Version, mock.last.Status = restored, 3, "draft"
	git("checkout", "-q", "--detach", first)
	write("README.md", "# Divergent")
	commit()
	mock.writes = nil
	if err := client.sync(ctx); err == nil || len(mock.writes) != 0 {
		t.Fatal("divergent checkout wrote data")
	}
}
