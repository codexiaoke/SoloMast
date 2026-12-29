package httpapi

import (
	"fmt"
	"net/http"
)

// SSEBroker fans out authorized real-time events to subscribed Web and Electron
// clients according to per-device refresh modes.
type SSEBroker struct{}

// NewSSEBroker constructs a real-time SSE fan-out scaffold (subscriptions land in M1+).
func NewSSEBroker() *SSEBroker { return &SSEBroker{} }

// ServeHTTP opens a lightweight Server-Sent Events stream with an initial heartbeat.
func (b *SSEBroker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	_, _ = fmt.Fprint(w, "event: ready\ndata: {\"status\":\"connected\"}\n\n")
	flusher.Flush()

	<-r.Context().Done()
}
