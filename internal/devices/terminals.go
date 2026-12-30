package devices

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"solomast/internal/platform/apperr"
	proto "solomast/internal/platform/deviceproto"
)

// Terminal describes one owner-scoped PTY without exposing its output.
type Terminal struct {
	ID, Title string
	Attached  bool
	ExpiresAt time.Time
}

type console struct {
	Terminal
	rootAccess bool
	owner      string
	stream     *Stream
	cancel     context.CancelFunc
	done       chan struct{}
	history    []byte
	client     chan proto.Frame
}

func missingTerminal() error {
	return apperr.NotFound("TERMINAL_NOT_FOUND", "Terminal has ended.")
}

// ManageTerminals keeps PTYs on the authenticated device link, independent of a browser socket.
func (s *Service) ManageTerminals(ctx context.Context, k Key, owner string, frame proto.Frame, title string, authorized func(context.Context) bool) ([]Terminal, error) {
	action, target := frame.Action, frame.Target
	v, ok := s.live.Load(k)
	if !ok {
		return nil, offline()
	}
	l, _ := v.(*link)
	title = strings.TrimSpace(title)
	if utf8.RuneCountInString(title) > 48 || strings.IndexFunc(title, unicode.IsControl) >= 0 {
		return nil, apperr.InvalidArgument("INVALID_TITLE", "Invalid session title.")
	}
	if action == "terminalNew" {
		st, err := s.Open(k)
		if err != nil {
			return nil, err
		}
		if st.l != l {
			st.Release()
			return nil, offline()
		}
		return s.startTerminal(ctx, k, st, owner, title, frame.RootAccess, authorized)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if action == "terminals" {
		items := []Terminal{}
		for _, term := range l.terminals {
			if term.owner == owner && term.rootAccess == frame.RootAccess {
				items = append(items, term.Terminal)
			}
		}
		slices.SortFunc(items, func(a, b Terminal) int { return a.ExpiresAt.Compare(b.ExpiresAt) })
		return items, nil
	}
	term := l.terminals[target]
	if term == nil || term.owner != owner || term.rootAccess != frame.RootAccess {
		return nil, missingTerminal()
	}
	switch action {
	case "terminalRename":
		if title == "" {
			return nil, apperr.InvalidArgument("INVALID_TITLE", "A title is required.")
		}
		term.Title = title
		return []Terminal{term.Terminal}, nil
	case "terminalEnd":
		delete(l.terminals, target)
		term.cancel()
		return []Terminal{}, nil
	}
	return nil, apperr.InvalidArgument("INVALID_ACTION", "Unknown terminal action.")
}

func (s *Service) startTerminal(ctx context.Context, k Key, st *Stream, owner, title string, rootAccess bool, authorized func(context.Context) bool) ([]Terminal, error) {
	l := st.l
	// Limit PTYs per host, including parallel opens before the first prompt arrives.
	l.mu.Lock()
	if len(l.terminals) >= 4 {
		l.mu.Unlock()
		st.Release()
		return nil, apperr.Conflict("TERMINAL_LIMIT", "Too many terminals.")
	}
	if title == "" {
		title = "Bash"
	}
	session := Terminal{ID: st.id, Title: title, ExpiresAt: time.Now().Add(30 * time.Minute)}
	life, cancel := context.WithDeadline(l.ctx, session.ExpiresAt)
	term := &console{Terminal: session, rootAccess: rootAccess, stream: st, owner: owner, cancel: cancel, done: make(chan struct{})}
	l.terminals[st.id] = term
	l.mu.Unlock()
	ready := make(chan struct{})
	// The link context, explicit end and hard deadline each terminate the reader.
	go func() {
		defer func() {
			cancel()
			l.mu.Lock()
			delete(l.terminals, st.id)
			close(term.done)
			l.mu.Unlock()
			st.Release()
			cleanup, stop := context.WithTimeout(context.WithoutCancel(life), 3*time.Second)
			defer stop()
			_ = st.Send(cleanup, proto.Frame{Kind: "close"})
			_ = s.Store.Audit(cleanup, k, owner, "terminal", "closed")
		}()
		if st.Send(life, proto.Frame{Kind: "open", RootAccess: rootAccess}) != nil {
			return
		}
		term.pump(life, ready, authorized)
	}()
	timer := time.NewTimer(8 * time.Second)
	defer timer.Stop()
	select {
	case <-ready:
		return []Terminal{session}, nil
	case <-ctx.Done():
		cancel()
		return nil, ctx.Err()
	case <-timer.C:
		cancel()
	case <-term.done:
	}
	return nil, apperr.Conflict("TERMINAL_UNAVAILABLE", "Terminal unavailable.")
}

func (t *console) pump(ctx context.Context, ready chan struct{}, authorized func(context.Context) bool) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	l := t.stream.l
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Detached sessions must still end on logout or loss of owner privileges.
			if !authorized(ctx) {
				return
			}
		case f, ok := <-t.stream.frames:
			if !ok || f.Kind != "output" {
				return
			}
			l.mu.Lock()
			t.history = append(t.history, f.Data...)
			if len(t.history) > 64<<10 {
				t.history = t.history[len(t.history)-(64<<10):]
			}
			if ready != nil {
				close(ready)
				ready = nil
			}
			if t.client != nil {
				select {
				case t.client <- f:
				default:
					// A slow browser can reattach without stalling the shared device connection.
					close(t.client)
					t.client = nil
					t.Attached = false
				}
			}
			l.mu.Unlock()
		}
	}
}

// AttachTerminal takes a single-writer lease and a consistent snapshot before live output.
func (s *Service) AttachTerminal(k Key, owner, target string, rootAccess bool) (*Stream, []byte, error) {
	v, ok := s.live.Load(k)
	if !ok {
		return nil, nil, offline()
	}
	l, _ := v.(*link)
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.terminals[target]
	if t == nil || t.owner != owner || t.rootAccess != rootAccess {
		return nil, nil, missingTerminal()
	}
	if t.client != nil {
		return nil, nil, apperr.Conflict("TERMINAL_BUSY", "Terminal already attached.")
	}
	ch := make(chan proto.Frame, 64)
	t.client = ch
	t.Attached = true
	return &Stream{l: l, id: target, frames: ch, ended: t.done, detach: func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if t.client == ch {
			t.client = nil
			t.Attached = false
		}
	}}, slices.Clone(t.history), nil
}
