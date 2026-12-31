package hostagent

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	"solomast/internal/platform/meshspec"
)

func TestDesktopTunnelLease(t *testing.T) {
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	loop := ""
	for _, iface := range interfaces {
		if iface.Flags&net.FlagLoopback != 0 && hasAddress(iface.Name, "127.0.0.1/8") {
			loop = iface.Name
			break
		}
	}
	if loop == "" {
		t.Skip("no IPv4 loopback")
	}
	g := testGrant(t)
	// A harmless local address exercises the kernel recheck without creating an adapter.
	g.Address = "127.0.0.1/8"
	for _, test := range []struct {
		name string
		stop bool
	}{{loop, true}, {loop, false}, {"unknown-test-interface", false}} {
		s := &LocalControlServer{shares: map[string]LocalShare{g.InstanceID: {tun: true}}}
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		client, server := net.Pipe()
		_ = server.SetDeadline(time.Now().Add(3 * time.Second))
		ready := make(chan struct{}, 1)
		done := make(chan struct{})
		go func() { defer close(done); s.leaseTunnel(ctx, client, g, true, ready) }()
		var req meshspec.TunnelRequest
		dec := json.NewDecoder(server)
		dec.DisallowUnknownFields()
		if dec.Decode(&req) != nil || req != meshspec.Grant(g).Request(true) {
			t.Fatal("unexpected privileged request")
		}
		if json.NewEncoder(server).Encode(test.name) != nil {
			t.Fatal("lost client")
		}
		if test.name == loop {
			select {
			case <-ready:
			case <-ctx.Done():
				t.Fatal("missing receipt")
			}
			if s.shares[g.InstanceID].LocalTarget != loop {
				t.Fatal("did not publish the actual interface name")
			}
			if test.stop {
				cancel()
				var b [1]byte
				if _, err = server.Read(b[:]); err != nil || b[0] != 1 {
					t.Fatal("expected stop notification")
				}
			}
		}
		_ = server.Close()
		select {
		case <-done:
		case <-time.After(4 * time.Second):
			t.Fatal("worker still running")
		}
		cancel()
		if len(ready) > 0 {
			t.Fatal("invalid interface marked ready")
		}
	}
}
