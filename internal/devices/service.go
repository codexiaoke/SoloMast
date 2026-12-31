// Package devices coordinates authenticated hosts independently of coding agents.
package devices

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
)

// Key scopes every live socket and stored observation to its workspace.
type Key struct{ Workspace, ID string }

// Host combines persisted state with live reachability.
type Host struct {
	ID            string
	Local, Online bool
	Seen          *time.Time
	Snapshot      proto.Snapshot
}

// Store owns the durable pairing and revocation boundary.
type Store interface {
	Invite(context.Context, string, string, time.Time) error
	Pair(context.Context, Key, []byte, string, bool) error
	Bound(context.Context, Key, []byte) bool
	List(context.Context, string) ([]Host, error)
	Metrics(context.Context, Key, time.Duration, int) (History, error)
	Observe(context.Context, Key, proto.Snapshot) error
	Revoke(context.Context, Key) error
	Audit(context.Context, Key, string, string, string) error
}

// Service maps device certificate subjects to live outbound connections.
type Service struct {
	CheckInventory func(Key)
	Store          Store
	Address        string
	Root           []byte
	live           sync.Map
}

type link struct {
	inventoryDue atomic.Bool
	ctx          context.Context
	mu           sync.Mutex
	terminals    map[string]*console
	conn         *websocket.Conn
	done         chan struct{}
	requests     sync.Map
}

// Online checks the current panel connection without treating an old snapshot as a heartbeat.
func (s *Service) Online(workspace, device string) bool {
	_, ok := s.live.Load(Key{workspace, device})
	return ok
}

// List only reports online when the current panel owns a live session.
func (s *Service) List(ctx context.Context, ws string) ([]Host, error) {
	hosts, err := s.Store.List(ctx, ws)
	for i, h := range hosts {
		hosts[i].Online = s.Online(ws, h.ID)
	}
	return hosts, err
}

// Invite embeds the panel trust anchor so pairing needs no external PKI.
func (s *Service) Invite(ctx context.Context, ws string) (string, time.Time, error) {
	end := time.Now().Add(10 * time.Minute)
	if s.Address == "" || len(s.Root) == 0 {
		return "", end, apperr.Conflict("DEVICE_LOCAL_ONLY", "Remote enrollment is disabled.")
	}
	token, err := crypto.RandomToken(32)
	if err != nil {
		return "", end, err
	}
	data, err := json.Marshal(proto.Invitation{Address: s.Address, Workspace: ws, Token: token, Root: s.Root})
	if err != nil {
		return "", end, err
	}
	return base64.RawURLEncoding.EncodeToString(data), end, s.Store.Invite(ctx, ws, crypto.HashToken(token), end)
}

// Serve disconnects stale clients and never replays ambiguous operations.
func (s *Service) Serve(ctx context.Context, k Key, pub []byte, c *websocket.Conn) {
	defer func() { _ = c.CloseNow() }()
	if !s.Store.Bound(ctx, k, pub) {
		return
	}
	life, stop := context.WithCancel(ctx)
	defer stop()
	l := &link{conn: c, done: make(chan struct{}), ctx: life, terminals: make(map[string]*console)}
	if old, ok := s.live.Swap(k, l); ok {
		prev, _ := old.(*link)
		_ = prev.conn.CloseNow()
	}
	defer s.live.CompareAndDelete(k, l)
	defer close(l.done)
	// A concurrent revocation may have committed before the connection was registered.
	if !s.Store.Bound(ctx, k, pub) {
		return
	}
	c.SetReadLimit(2 << 20)
	var nextCheck time.Time
	last := time.Now()
	for {
		var f proto.Frame
		read, cancel := context.WithDeadline(ctx, last.Add(25*time.Second))
		err := wsjson.Read(read, c, &f)
		cancel()
		if err != nil {
			return
		}
		switch f.Kind {
		case "snapshot":
			if f.Snapshot == nil || len(f.Snapshot.Samples) > 120 || len(f.Snapshot.Addresses) > 64 {
				return
			}
			if s.Store.Observe(ctx, k, *f.Snapshot) != nil {
				return
			}
			last = time.Now()
			// Schedule after the snapshot commits so a fresh local pause takes precedence.
			if s.CheckInventory != nil && f.Snapshot.Apps && !f.Snapshot.Paused && (l.inventoryDue.Swap(false) || !last.Before(nextCheck)) {
				nextCheck = last.Add(5 * time.Minute)
				s.CheckInventory(k)
			}
		case "output", "result", "close":
			if ch, ok := l.requests.Load(f.ID); ok {
				replies, _ := ch.(chan proto.Frame)
				select {
				case replies <- f:
				default:
					// Terminate only the saturated stream, never other terminals or file requests.
					if _, loaded := l.requests.LoadAndDelete(f.ID); loaded {
						close(replies)
					}
				}
			}
		}
	}
}

// Stream routes replies only to the session which initiated an operation.
type Stream struct {
	ended  <-chan struct{}
	detach func()
	l      *link
	id     string
	frames chan proto.Frame
}

// Open allocates a connection-local request identifier.
func (s *Service) Open(k Key) (*Stream, error) {
	v, ok := s.live.Load(k)
	if !ok {
		return nil, offline()
	}
	l, _ := v.(*link)
	st := &Stream{l: l, id: id.NewOperation().String(), frames: make(chan proto.Frame, 64)}
	st.l.requests.Store(st.id, st.frames)
	return st, nil
}

// Send prevents caller-controlled identifiers from crossing streams.
func (st *Stream) Send(ctx context.Context, f proto.Frame) error {
	if st.detach != nil {
		st.l.mu.Lock()
		t := st.l.terminals[st.id]
		valid := t != nil && t.client == st.frames
		st.l.mu.Unlock()
		if !valid {
			return missingTerminal()
		}
	}
	f.ID = st.id
	return proto.Send(ctx, st.l.conn, f)
}

// Next ends waiting requests on disconnect or cancellation.
func (st *Stream) Next(ctx context.Context) (proto.Frame, error) {
	select {
	case <-st.ended:
		return proto.Frame{}, context.Canceled
	case f, ok := <-st.frames:
		if !ok {
			return proto.Frame{}, context.Canceled
		}
		return f, nil
	case <-st.l.done:
		return proto.Frame{}, offline()
	case <-ctx.Done():
		return proto.Frame{}, ctx.Err()
	}
}

// Release removes a pending routing entry without closing the shared connection.
func (st *Stream) Release() {
	if st.detach != nil {
		st.detach()
		return
	}
	st.l.requests.Delete(st.id)
}
func offline() error { return apperr.Conflict("DEVICE_OFFLINE", "Device is offline.") }

// Operate dispatches one finite operation or revokes a binding, including offline devices.
func (s *Service) Operate(ctx context.Context, k Key, f proto.Frame) (proto.Frame, error) {
	if f.Action == "revoke" {
		if err := s.Store.Revoke(ctx, k); err != nil {
			return proto.Frame{}, apperr.NotFound("DEVICE_NOT_FOUND", "Device unavailable.")
		}
		if l, ok := s.live.LoadAndDelete(k); ok {
			prev, _ := l.(*link)
			_ = prev.conn.CloseNow()
		}
		return proto.Frame{}, nil
	}
	st, err := s.Open(k)
	if err != nil {
		return proto.Frame{}, err
	}
	defer st.Release()
	timeout := 12 * time.Second
	if f.Action == "application" || f.Action == "hosting" {
		timeout = 260 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	f.Kind = "action"
	if err := st.Send(ctx, f); err != nil {
		return proto.Frame{}, offline()
	}
	out, err := operationResult(st.Next(ctx))
	if err == nil && (f.Action == "application" && f.Destination == "deploy" || f.Action == "hosting" && f.Destination == "apply") {
		st.l.inventoryDue.Store(true)
	}
	return out, err
}

func operationResult(out proto.Frame, err error) (proto.Frame, error) {
	if err != nil || out.Kind != "result" {
		return proto.Frame{}, apperr.Unavailable("DEVICE_TIMEOUT", "Device did not confirm the result.", err)
	}
	if out.Error == "busy" {
		return proto.Frame{}, apperr.Conflict("DEVICE_BUSY", "Device operation queue is full. Try again shortly.")
	}
	if out.Error != "" {
		return proto.Frame{}, apperr.Conflict("DEVICE_REFUSED", "Device refused this operation. Check local permissions or refresh.")
	}
	return out, nil
}
