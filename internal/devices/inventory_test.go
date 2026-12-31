package devices

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	proto "solomast/internal/platform/deviceproto"
)

type inventoryBinding struct {
	Store
	observations chan struct{}
}

func (inventoryBinding) Bound(context.Context, Key, []byte) bool { return true }
func (b inventoryBinding) Observe(_ context.Context, _ Key, _ proto.Snapshot) error {
	b.observations <- struct{}{}
	return nil
}

func TestInventoryCheckOnConnectionAndPublish(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	k := Key{"workspace", "device"}
	binding := inventoryBinding{observations: make(chan struct{}, 8)}
	checks := make(chan Key, 8)
	svc := &Service{Store: binding, CheckInventory: func(key Key) { checks <- key }}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		svc.Serve(ctx, k, nil, conn)
	}))
	defer server.Close()
	//nolint:bodyclose // WebSocket Dial consumes and closes the handshake response.
	conn, _, err := websocket.Dial(ctx, strings.Replace(server.URL, "http", "ws", 1), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()
	heartbeat := func(apps, paused bool) {
		t.Helper()
		if e := proto.Send(ctx, conn, proto.Frame{Kind: "snapshot", Snapshot: &proto.Snapshot{Apps: apps, Paused: paused}}); e != nil {
			t.Fatal(e)
		}
		select {
		case <-binding.observations:
		case <-ctx.Done():
			t.Fatal("missing snapshot")
		}
	}
	expectCheck := func() {
		t.Helper()
		select {
		case got := <-checks:
			if got != k {
				t.Fatal(got)
			}
		case <-ctx.Done():
			t.Fatal("missing inventory check")
		}
	}
	heartbeat(false, false)
	heartbeat(true, true)
	heartbeat(true, false)
	expectCheck()
	heartbeat(true, false)
	// The next round trip is a barrier for the preceding heartbeats.
	result := make(chan error, 1)
	go func() {
		_, e := svc.Operate(ctx, k, proto.Frame{Action: "hosting", Destination: "apply"})
		result <- e
	}()
	var f proto.Frame
	if e := wsjson.Read(ctx, conn, &f); e != nil || f.Action != "hosting" {
		t.Fatal(f, e)
	}
	if e := proto.Send(ctx, conn, proto.Frame{ID: f.ID, Kind: "result", Content: "running"}); e != nil {
		t.Fatal(e)
	}
	if e := <-result; e != nil {
		t.Fatal(e)
	}
	heartbeat(true, true)
	heartbeat(true, false)
	expectCheck()
	heartbeat(true, false)
	heartbeat(true, false)
	if len(checks) != 0 {
		t.Fatal("unexpected inventory checks")
	}
}
