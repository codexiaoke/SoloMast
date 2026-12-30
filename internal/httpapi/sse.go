package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"solomast/internal/platform/id"
)

const (
	sseSubscriberBuffer = 32
	sseHeartbeatPeriod  = 25 * time.Second
)

type sseMessage struct {
	eventType string
	data      []byte
}

// WorkspaceReadChecker validates that an authenticated user may subscribe to a workspace SSE stream.
type WorkspaceReadChecker interface {
	CanReadWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
}

// SSEBroker fans out authorized workspace-scoped real-time events (such as
// background task progress updates) to connected Web and Electron clients.
type SSEBroker struct {
	mu      sync.RWMutex
	clients map[id.WorkspaceID]map[chan sseMessage]struct{}
	access  WorkspaceReadChecker
	done    chan struct{}
	stop    sync.Once
}

// NewSSEBroker constructs a real-time SSE fan-out broker.
func NewSSEBroker() *SSEBroker {
	return &SSEBroker{
		clients: make(map[id.WorkspaceID]map[chan sseMessage]struct{}),
		done:    make(chan struct{}),
	}
}

// Shutdown releases long-lived streams so HTTP shutdown can drain ordinary requests.
func (b *SSEBroker) Shutdown() {
	b.stop.Do(func() { close(b.done) })
}

// SetAccessChecker attaches workspace authorization verification for SSE subscriptions.
func (b *SSEBroker) SetAccessChecker(checker WorkspaceReadChecker) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.access = checker
}

// PublishWorkspaceEvent broadcasts a JSON payload to all active subscribers of
// workspaceID without blocking slow consumers.
func (b *SSEBroker) PublishWorkspaceEvent(workspaceID id.WorkspaceID, eventType string, payload any) {
	if workspaceID.IsZero() || eventType == "" {
		return
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	msg := sseMessage{eventType: eventType, data: raw}

	b.mu.RLock()
	subs := b.clients[workspaceID]
	for ch := range subs {
		// Drop rather than block if a client stalls so background workers never hang.
		select {
		case ch <- msg:
		default:
		}
	}
	b.mu.RUnlock()
}

// ServeHTTP opens a Server-Sent Events stream scoped to ?workspaceId=wks_... when
// provided, verifying workspace read membership for authenticated callers.
func (b *SSEBroker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	var wsID id.WorkspaceID
	if rawWS := strings.TrimSpace(r.URL.Query().Get("workspaceId")); rawWS != "" {
		parsed, err := id.ParseWorkspace(rawWS)
		if err != nil {
			http.Error(w, "invalid workspaceId", http.StatusBadRequest)
			return
		}
		wsID = parsed

		b.mu.RLock()
		checker := b.access
		b.mu.RUnlock()
		if checker != nil {
			actor, ok := actorFromContext(r.Context())
			if !ok {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if err := checker.CanReadWorkspace(r.Context(), actor.UserID, wsID); err != nil {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	var ch chan sseMessage
	if !wsID.IsZero() {
		ch = b.subscribe(wsID)
		defer b.unsubscribe(wsID, ch)
	}

	_, _ = fmt.Fprint(w, "event: ready\ndata: {\"status\":\"connected\"}\n\n")
	flusher.Flush()

	ticker := time.NewTicker(sseHeartbeatPeriod)
	defer ticker.Stop()

	for {
		select {
		case <-b.done:
			return
		case <-r.Context().Done():
			return
		case <-ticker.C:
			_, _ = fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		case msg, open := <-ch:
			if !open {
				return
			}
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", msg.eventType, msg.data)
			flusher.Flush()
		}
	}
}

func (b *SSEBroker) subscribe(wsID id.WorkspaceID) chan sseMessage {
	ch := make(chan sseMessage, sseSubscriberBuffer)
	b.mu.Lock()
	if b.clients[wsID] == nil {
		b.clients[wsID] = make(map[chan sseMessage]struct{})
	}
	b.clients[wsID][ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *SSEBroker) unsubscribe(wsID id.WorkspaceID, ch chan sseMessage) {
	b.mu.Lock()
	if subs, ok := b.clients[wsID]; ok {
		delete(subs, ch)
		if len(subs) == 0 {
			delete(b.clients, wsID)
		}
	}
	b.mu.Unlock()
}
