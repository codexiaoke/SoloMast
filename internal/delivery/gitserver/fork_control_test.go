package gitserver

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"solomast/internal/platform/id"
)

func TestForkLeasesOppositeDirections(t *testing.T) {
	t.Parallel()
	s := New(nil, nil)
	t.Cleanup(s.cancelReads)
	a, b := id.NewRepository(), id.NewRepository()
	start := make(chan struct{})
	release := make(chan struct{})
	var done sync.WaitGroup
	var unblock sync.Once
	finish := func() { unblock.Do(func() { close(release) }); done.Wait() }
	defer finish()
	results := make(chan bool, 2)
	for _, pair := range [][]string{{a, b}, {b, a}} {
		done.Go(func() {
			<-start
			ok := s.enterRepos(pair, true)
			if !slices.IsSorted(pair) {
				t.Error("opposite directions acquired different orders")
			}
			results <- ok
			if ok {
				<-release
				s.leaveRepos(pair, true)
			}
		})
	}
	close(start)
	acquired := 0
	for range 2 {
		select {
		case ok := <-results:
			if ok {
				acquired++
			}
		case <-time.After(2 * time.Second):
			t.Fatal("opposite directions blocked each other")
		}
	}
	if acquired != 1 || s.snapshot().ActiveTransfers != 1 || s.enter(a, true) || s.enter(b, true) {
		t.Fatal("both tips must be stable under a single lease")
	}
	finish()
	if s.snapshot().ActiveTransfers != 0 || !s.enter(b, true) {
		t.Fatal("lease not released")
	}
	if s.enterRepos([]string{a, b}, true) || !s.enter(a, true) {
		t.Fatal("busy peer left a partial reservation")
	}
	s.leave(a, true)
	s.leave(b, true)
}

func TestForkControlRejectsInvalidIdentities(t *testing.T) {
	t.Parallel()
	s := New(nil, nil)
	t.Cleanup(s.cancelReads)
	mux := s.ControlHandler()
	ws, repo := id.NewWorkspace().String(), id.NewRepository()
	base := "/v1/repos/" + ws + "/" + repo + "/"
	for _, tc := range []struct{ op, body string }{
		{"forks/create", `{"peerWorkspaceId":"` + ws + `","peerRepositoryId":"` + repo + `"}`},
		{"forks/sync", `{"peerWorkspaceId":"invalid"}`},
		{"forks/sync-preview", `{"branch":"main","path":"outside"}`},
		{"cross-prs/not-a-pr/snapshot", `{}`},
		{"cross-prs/" + id.NewPullRequest() + "/merge", `{"sourceRepositoryId":"invalid"}`},
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, base+tc.op, strings.NewReader(tc.body)))
		if w.Code != 400 || s.snapshot().ActiveTransfers != 0 {
			t.Errorf("%s: %d", tc.op, w.Code)
		}
	}
}
