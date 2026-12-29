package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/httpapi"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/clock"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(context.Context) error { return s.err }

func TestGetHealth(t *testing.T) {
	t.Parallel()

	fixedTime := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("healthy database returns 200", func(t *testing.T) {
		t.Parallel()
		srv := httpapi.NewServer(httpapi.Deps{
			Version: "0.1.0-test",
			Logger:  discardLogger,
			DB:      stubPinger{},
			Clock:   clock.Fixed{Current: fixedTime},
		})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/health", nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
		}
		if reqID := rec.Header().Get("X-Request-Id"); !strings.HasPrefix(reqID, "req_") {
			t.Fatalf("expected req_ X-Request-Id header, got %q", reqID)
		}

		var got generated.HealthResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		want := generated.HealthResponse{
			Status:    generated.HealthResponseStatusOk,
			Version:   "0.1.0-test",
			Database:  generated.HealthResponseDatabaseOk,
			Timestamp: fixedTime,
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Fatalf("health response mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("unavailable database returns safe 503 without leaking internal error", func(t *testing.T) {
		t.Parallel()
		srv := httpapi.NewServer(httpapi.Deps{
			Version: "0.1.0-test",
			Logger:  discardLogger,
			DB:      stubPinger{err: errors.New("password=topsecret connection refused")},
			Clock:   clock.Fixed{Current: fixedTime},
		})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/health", nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
		}
		if strings.Contains(rec.Body.String(), "topsecret") {
			t.Fatalf("response leaked internal error detail: %s", rec.Body.String())
		}

		var got generated.ErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode error response: %v", err)
		}
		if got.Code != "DATABASE_UNAVAILABLE" || !got.Retryable || !strings.HasPrefix(got.RequestId, "req_") {
			t.Fatalf("unexpected error response: %+v", got)
		}
	})
}
