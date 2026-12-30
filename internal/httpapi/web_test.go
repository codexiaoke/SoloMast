package httpapi_test

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"solomast/internal/httpapi"
)

func TestEmbeddedWorkbench(t *testing.T) {
	t.Parallel()
	web := fstest.MapFS{
		"index.html":          {Data: []byte("<!doctype html>workbench")},
		"assets/main-a123.js": {Data: []byte("alert(1)")},
	}
	srv := httpapi.NewServer(httpapi.Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Web: web})
	for _, tc := range []struct {
		method, path string
		status       int
		body         string
	}{
		{"GET", "/", 200, "<!doctype html>workbench"},
		{"GET", "/projects/example/envs?history=all", 200, "<!doctype html>workbench"},
		{"HEAD", "/login", 200, ""},
		{"GET", "/assets/main-a123.js", 200, "alert(1)"},
		{"HEAD", "/assets/main-a123.js", 200, ""},
		{"GET", "/assets/missing.js", 404, ""},
		{"GET", "/assets/", 404, ""},
		{"GET", "/assets/../index.html", 404, ""},
		{"GET", "/api/v1/no-such-operation", 404, ""},
		{"GET", "/mcp/unknown", 404, ""},
		{"GET", "/entry/", 404, ""},
		{"GET", "/.env", 404, ""},
		{"POST", "/projects", 404, ""},
		{"GET", "/api/v1/auth/me", 401, ""},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, r)
			if rec.Code != tc.status || (tc.status == 200 && rec.Body.String() != tc.body) {
				t.Fatalf("got %d %.100s", rec.Code, rec.Body.String())
			}
			if tc.status == 200 && rec.Header().Get("Cache-Control") == "" {
				t.Fatal("missing asset cache policy")
			}
		})
	}
}
