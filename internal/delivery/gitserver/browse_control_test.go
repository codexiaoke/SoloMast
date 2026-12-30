package gitserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/id"
)

type browseStore struct {
	Store
	ready                     delivery.Repository
	pending, offline, deleted string
}

func (b browseStore) ByID(_ context.Context, ws, repo string) (delivery.Repository, error) {
	if ws == b.ready.WorkspaceID {
		switch repo {
		case b.ready.ID:
			return b.ready, nil
		case b.pending:
			return delivery.Repository{ID: repo, WorkspaceID: ws, State: "provisioning"}, nil
		case b.deleted:
			now := time.Now().UTC()
			return delivery.Repository{ID: repo, WorkspaceID: ws, State: "ready", DeletedAt: &now}, nil
		case b.offline:
			return delivery.Repository{}, errors.New("private lookup failure")
		}
	}
	return delivery.Repository{}, delivery.Missing()
}

func TestBrowseControl(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "store")
	if err := gitexec.Initialize(root); err != nil {
		t.Fatal(err)
	}
	disk, err := gitexec.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), Name: "test", State: "provisioning", DefaultBranch: "main"}
	if err := disk.Prepare(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.State = "ready"
	store := browseStore{ready: r, pending: id.NewRepository(), offline: id.NewRepository(), deleted: id.NewRepository()}
	s := New(store, disk)
	defer s.cancelReads()
	host := httptest.NewServer(s.ControlHandler())
	defer host.Close()
	check := func(ws, repo, p string, status int, code string) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, host.URL+"/v1/repos/"+ws+"/"+repo+"/"+p, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := host.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		data, err := io.ReadAll(io.LimitReader(res.Body, 4096))
		if err != nil || res.StatusCode != status || res.Header.Get("Content-Type") != "application/json" || strings.Contains(string(data), "private") {
			t.Fatalf("%s: %d %s %v", p, res.StatusCode, data, err)
		}
		var got gitlocal.Error
		if err = json.Unmarshal(data, &got); err != nil || got.Code != code {
			t.Fatalf("%s: %s %v", p, data, err)
		}
	}
	check("invalid", r.ID, "branches", 400, "INVALID_GIT_REQUEST")
	check(r.WorkspaceID, "bad", "tags", 400, "INVALID_GIT_REQUEST")
	check(id.NewWorkspace().String(), r.ID, "commit", 404, "REPOSITORY_NOT_FOUND")
	check(r.WorkspaceID, store.deleted, "tree", 404, "REPOSITORY_NOT_FOUND")
	check(r.WorkspaceID, store.pending, "tree", 409, "REPOSITORY_NOT_READY")
	check(r.WorkspaceID, store.offline, "tags", 503, "UNAVAILABLE")
	check(r.WorkspaceID, r.ID, "tree", 404, "EMPTY_REPOSITORY")
	check(r.WorkspaceID, r.ID, "archive?format=zip&ref=missing", 404, "REF_NOT_FOUND")
	for _, p := range []string{"tree?path=..", "tree?ref=a&ref=b", "blob?maxBytes=-1", "blob?maxBytes=bad", "commits?limit=101", "commits?limit=0", "commits?cursor=bad", "compare?mode=bad", "commit?ref=--help", "search?q=x&ignoreCase=nope", "search?limit=501&q=a", "search?limit=xyz", "blame?path=/tmp", "archive?format=tar"} {
		check(r.WorkspaceID, r.ID, p, 400, "INVALID_GIT_REQUEST")
	}
	if s.snapshot().ActiveTransfers != 0 {
		t.Fatal("leaked read slot")
	}
	for range 32 {
		if !s.enter(r.ID, false) {
			t.Fatal("expected free slot")
		}
	}
	check(r.WorkspaceID, r.ID, "tags", 503, "UNAVAILABLE")
	for range 32 {
		s.leave(r.ID, false)
	}
	s.mu.Lock()
	s.status.State = "draining"
	s.mu.Unlock()
	check(r.WorkspaceID, r.ID, "branches", 503, "UNAVAILABLE")
}

func TestBrowseReadCancellation(t *testing.T) {
	t.Parallel()
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), State: "ready"}
	store := &drainStore{ready: r, readStarted: make(chan context.Context, 1)}
	s := New(store, nil)
	mux := http.NewServeMux()
	s.RegisterBrowseControl(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	defer s.cancelReads()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/v1/repos/"+r.WorkspaceID+"/"+r.ID+"/archive?format=zip", nil)
	if err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() {
		res, err := server.Client().Do(req)
		if err == nil {
			_ = res.Body.Close()
			if res.StatusCode != http.StatusServiceUnavailable {
				err = errors.New("expected interrupted request")
			}
		}
		finished <- err
	}()
	select {
	case <-store.readStarted:
		if s.snapshot().ActiveTransfers != 1 {
			t.Error("archive did not reserve a read slot")
		}
		s.cancelReads()
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := <-finished; err != nil || s.snapshot().ActiveTransfers != 0 {
		t.Fatal("archive did not drain", err)
	}
}
