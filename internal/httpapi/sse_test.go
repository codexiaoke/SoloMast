package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"solomast/internal/httpapi"
	"solomast/internal/platform/id"
)

func TestPanelShutdownWithOpenEventStreams(t *testing.T) {
	broker := httpapi.NewSSEBroker()
	server := httptest.NewServer(broker)
	server.Config.RegisterOnShutdown(broker.Shutdown)
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	for _, path := range []string{"/", "/?workspaceId=" + id.NewWorkspace().String()} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatalf("stream failed to open: %s", resp.Status)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := server.Config.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown with active streams: %v", err)
	}
}
