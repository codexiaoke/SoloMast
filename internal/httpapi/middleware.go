// Package httpapi implements the centralized Chi HTTP transport layer,
// middleware, SSE event fan-out, and thin strict-server OpenAPI handlers.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

type ctxKeyRequestID struct{}

// requestIDFromContext extracts the assigned RequestID from ctx.
func requestIDFromContext(ctx context.Context) id.RequestID {
	val, ok := ctx.Value(ctxKeyRequestID{}).(id.RequestID)
	if !ok {
		return ""
	}
	return val
}

func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := id.NewRequest()
		w.Header().Set("X-Request-Id", reqID.String())
		ctx := context.WithValue(r.Context(), ctxKeyRequestID{}, reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

// Flush forwards streaming flushes (SSE) through the logging wrapper.
func (sr *statusRecorder) Flush() {
	if flusher, ok := sr.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// Unwrap exposes the underlying ResponseWriter for http.ResponseController.
func (sr *statusRecorder) Unwrap() http.ResponseWriter {
	return sr.ResponseWriter
}

func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			path := r.URL.Path
			if strings.HasPrefix(path, "/entry/") {
				path = "/entry/[redacted]"
			}
			logger.Info("http request",
				"request_id", requestIDFromContext(r.Context()).String(),
				"method", r.Method,
				"path", path,
				"status", rec.status,
				"duration_ms", time.Since(start).Milliseconds(),
			)
		})
	}
}

func recoverPanic(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					logger.Error("http handler panic",
						"request_id", requestIDFromContext(r.Context()).String(),
						"panic", rec,
						"stack", string(debug.Stack()),
					)
					writeError(w, r, logger, nil)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// writeError is the single HTTP error boundary: it logs once and maps domain
// errors to safe JSON payloads without leaking SQL, stacks, or internal paths.
func writeError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	reqID := requestIDFromContext(r.Context()).String()
	resp := generated.ErrorResponse{
		Code:      "INTERNAL_ERROR",
		Message:   "An unexpected error occurred.",
		RequestId: reqID,
		Retryable: false,
	}
	status := http.StatusInternalServerError

	if appErr, ok := apperr.As(err); ok {
		status = appErr.HTTPStatus()
		resp.Code = appErr.Code
		resp.Message = appErr.Message
		resp.Retryable = appErr.Retryable
		if len(appErr.Details) > 0 {
			details := appErr.Details
			resp.Details = &details
		}
		if status >= http.StatusInternalServerError {
			logger.Error("request failed", "request_id", reqID, "code", appErr.Code, "err", err)
		} else {
			logger.Warn("request rejected", "request_id", reqID, "code", appErr.Code, "status", status)
		}
	} else if err != nil {
		logger.Error("unhandled request error", "request_id", reqID, "err", err)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}
