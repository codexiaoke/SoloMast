package gitserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

func (*drainStore) HasPullMirror(context.Context, delivery.Repository) (bool, error) {
	return false, nil
}
func (s *writeStore) HasPullMirror(context.Context, delivery.Repository) (bool, error) {
	return s.mirror.Load(), nil
}
func (*writeStore) ActiveMirror(context.Context, delivery.MirrorTask) (delivery.RepositoryMirror, error) {
	return delivery.RepositoryMirror{}, nil
}

func TestMirrorControlChecks(t *testing.T) {
	t.Parallel()
	f := newWriteFixture(t)
	ctx, r := t.Context(), f.repo
	actor := id.UserID(r.OwnerID)
	_, err := f.SyncMirror(ctx, r, delivery.MirrorTask{WorkspaceID: r.WorkspaceID, MirrorID: id.NewGitMirror(), OperationID: id.NewOperation().String()}, delivery.RemoteAuth{})
	expectWriteFailure(t, err, 409, "MIRROR_CHANGED")
	_, err = f.GCLFSObjects(ctx, r, id.NewUser(), 1)
	expectWriteFailure(t, err, 403, "FORBIDDEN")
	f.store.inactive.Store(true)
	_, err = f.GCLFSObjects(ctx, r, actor, 1)
	expectWriteFailure(t, err, 403, "FORBIDDEN")
	f.store.inactive.Store(false)
	_, err = f.GCLFSObjects(ctx, r, actor, -1)
	expectWriteFailure(t, err, 400, "INVALID_GIT_REQUEST")
	if !f.server.enter(r.ID, true) {
		t.Fatal("cannot reserve writer")
	}
	_, err = f.GCLFSObjects(ctx, r, actor, 1)
	expectWriteFailure(t, err, 503, "UNAVAILABLE")
	_, err = f.GetLFSStatus(ctx, r)
	expectWriteFailure(t, err, 503, "UNAVAILABLE")
	f.server.leave(r.ID, true)
	release, ok := f.server.stableRead(r.ID)
	if !ok {
		t.Fatal("cannot reserve inventory scan")
	}
	_, err = f.GCLFSObjects(ctx, r, actor, 1)
	expectWriteFailure(t, err, 503, "UNAVAILABLE")
	release()
	if _, err = f.GCLFSObjects(ctx, r, actor, 1); err != nil {
		t.Fatal(err)
	}
}

func TestLFSDisabledAndInvalidConfiguration(t *testing.T) {
	t.Parallel()
	host := New(nil, nil)
	t.Cleanup(host.cancelReads)
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	for _, base := range []string{"http://example.com", "https://user:secret@example.com", "https://example.com?token=no"} {
		if host.ConfigureLFS(root, base, 1) == nil {
			t.Fatal("accepted invalid LFS base")
		}
	}
	if host.ConfigureLFS(root, "https://example.com", 0) == nil {
		t.Fatal("accepted zero object limit")
	}
	if err = host.ConfigureLFS(root, "", delivery.DefaultLFSMaxObjectSize); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	host.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/test.git/info/lfs/objects/batch", nil))
	if w.Code != 503 || w.Header().Get("Content-Type") != lfsMediaType || !strings.Contains(w.Body.String(), "not enabled") {
		t.Fatalf("disabled response: %d %s", w.Code, w.Body)
	}
}
