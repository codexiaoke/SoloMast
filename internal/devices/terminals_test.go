package devices

import (
	"bytes"
	"context"
	"testing"
	"time"

	proto "solomast/internal/platform/deviceproto"
)

func TestTerminalLeaseAndHistory(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	k := Key{Workspace: "a", ID: "d"}
	s := &Service{}
	l := &link{ctx: ctx, terminals: make(map[string]*console), done: make(chan struct{})}
	st := &Stream{id: "test", l: l, frames: make(chan proto.Frame, 2)}
	term := &console{Terminal: Terminal{ID: st.id, Title: "build"}, owner: "owner", stream: st, done: make(chan struct{}), cancel: cancel}
	l.terminals[st.id] = term
	s.live.Store(k, l)
	ready := make(chan struct{})
	go func() {
		defer close(term.done)
		term.pump(ctx, ready, func(context.Context) bool { return true })
	}()
	defer func() { cancel(); <-term.done }()
	st.frames <- proto.Frame{Kind: "output", Data: bytes.Repeat([]byte{'a'}, 70000)}
	select {
	case <-ready:
	case <-ctx.Done():
		t.Fatal("no prompt")
	}
	if _, _, err := s.AttachTerminal(k, "another", st.id, false); err == nil {
		t.Fatal("cross-user attach")
	}
	if _, _, err := s.AttachTerminal(Key{Workspace: "b", ID: k.ID}, "owner", st.id, false); err == nil {
		t.Fatal("cross-workspace attach")
	}
	if _, _, err := s.AttachTerminal(k, "owner", st.id, true); err == nil {
		t.Fatal("cross-privilege attach")
	}
	if _, err := s.ManageTerminals(ctx, k, "owner", proto.Frame{Action: "terminalEnd", Target: st.id, RootAccess: true}, "", nil); err == nil {
		t.Fatal("cross-privilege end")
	}
	for _, op := range []string{"terminalEnd", "terminalRename"} {
		if _, err := s.ManageTerminals(ctx, k, "another", proto.Frame{Action: op, Target: st.id}, "new", nil); err == nil {
			t.Fatal(op)
		}
	}
	a, history, err := s.AttachTerminal(k, "owner", st.id, false)
	if err != nil || len(history) != 64<<10 {
		t.Fatal("history not bounded", err)
	}
	if _, _, err := s.AttachTerminal(k, "owner", st.id, false); err == nil {
		t.Fatal("shared input")
	}
	a.Release()
	if err := a.Send(ctx, proto.Frame{Kind: "input"}); err == nil {
		t.Fatal("stale lease accepted")
	}
	b, _, err := s.AttachTerminal(k, "owner", st.id, false)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Release()
	a.Release()
	st.frames <- proto.Frame{Kind: "output", Data: []byte("next")}
	f, err := b.Next(ctx)
	if err != nil || string(f.Data) != "next" {
		t.Fatal("missing output", err)
	}
	b.Release()
	c, history, err := s.AttachTerminal(k, "owner", st.id, false)
	if err != nil || !bytes.HasSuffix(history, []byte("next")) {
		t.Fatal("lost history")
	}
	defer c.Release()
	items, err := s.ManageTerminals(ctx, k, "owner", proto.Frame{Action: "terminalRename", Target: st.id}, " renamed ", nil)
	if err != nil || len(items) != 1 || !items[0].Attached || items[0].Title != "renamed" {
		t.Fatal(items, err)
	}
	if _, err = s.ManageTerminals(ctx, k, "owner", proto.Frame{Action: "terminalEnd", Target: st.id}, "", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.AttachTerminal(k, "owner", st.id, false); err == nil {
		t.Fatal("ended terminal accepted a client")
	}
}
