package httpapi_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"solomast/internal/httpapi"
	"solomast/internal/platform/id"
)

func TestGitJSONRequestLimits(t *testing.T) {
	t.Parallel()
	h := httpapi.NewServer(httpapi.Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	ws := "/api/v1/workspaces/" + id.NewWorkspace().String()
	repos := ws + "/repositories"
	repo := repos + "/" + id.NewRepository()
	for _, tc := range []struct {
		method, path string
		limit        int64
	}{
		{"POST", repos, 2 << 20}, {"PATCH", repo, 2 << 20}, {"POST", repo + "/commits", 2 << 20}, {"POST", repo + "/pull-requests", 2 << 20},
		{"GET", "/api/v1/public/repositories/ws/code/refs", 2 << 20}, {"GET", "/api/v1/apps/solomast-git/diagnostics", 4096},
		{"POST", repo + "/backups", 4096}, {"PUT", repo + "/backup-schedule", 4096}, {"POST", repo + "/webhooks", 1 << 20},
		{"POST", repo + "/releases", 1 << 20}, {"POST", ws + "/repository-imports/preview", 8 << 20}, {"POST", ws + "/repository-imports", 8 << 20},
	} {
		for _, over := range []int64{0, 1} {
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, strings.NewReader("{}"))
			req.ContentLength = tc.limit + over
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if (rec.Code == http.StatusRequestEntityTooLarge) != (over == 1) {
				t.Fatalf("%s %d: %d", tc.path, req.ContentLength, rec.Code)
			}
		}
	}
	// Unknown lengths must still stop the generated JSON decoder.
	req := httptest.NewRequestWithContext(t.Context(), "POST", repos, strings.NewReader(strings.Repeat(" ", 2<<20)+"{}"))
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "request body too large") {
		t.Fatal(rec.Code, rec.Body.String())
	}
}
