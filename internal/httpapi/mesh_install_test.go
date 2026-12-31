package httpapi_test

import (
	"context"
	"testing"

	"solomast/internal/devices"
	api "solomast/internal/httpapi/generated"
	"solomast/internal/mesh"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
)

type installationFleet struct {
	host    devices.Host
	key     devices.Key
	frames  []proto.Frame
	receipt string
}

func (f *installationFleet) List(context.Context, string) ([]devices.Host, error) {
	return []devices.Host{f.host}, nil
}
func (f *installationFleet) Operate(_ context.Context, key devices.Key, req proto.Frame) (proto.Frame, error) {
	f.key = key
	f.frames = append(f.frames, req)
	return proto.Frame{Content: f.receipt}, nil
}

func TestNetworkInstallRelay(t *testing.T) {
	p := newMeshPanel(t)
	i := &p.svc.Issuers[0]
	r := mesh.Relay{ID: "east", Node: "edge", DeviceID: id.NewDevice().String(), Listen: "127.0.0.1:23001", Peer: "tcp://east.example:23001"}
	i.Relays = []mesh.Relay{r}
	f := &installationFleet{host: devices.Host{ID: r.DeviceID, Snapshot: proto.Snapshot{System: "Ubuntu", HostingMode: "full", Apps: true, RootAccess: true, RelayInstall: true}}}
	p.svc.Fleet = f
	n := p.change(api.NetworkChange{Action: "create", Name: "Lab", Cidr: i.CIDR}, 200)
	slot := p.read().Networks[0].Relays[0]
	if slot.DeviceId != r.DeviceID {
		t.Fatal("missing installation target")
	}
	op := api.NetworkChange{Action: "installRelay", NetworkId: n, RelayId: r.ID, Binding: slot.Binding}
	p.change(op, 409)
	f.host.Online = true
	f.host.Snapshot.Paused = true
	p.change(op, 409)
	f.host.Snapshot.Paused = false
	f.host.Snapshot.Apps = false
	p.change(op, 409)
	f.host.Snapshot.Apps = true
	op.Version = 1
	p.change(op, 409)
	op.Version = 0
	i.Relays[0].DeviceID = id.NewDevice().String()
	f.host.ID = i.Relays[0].DeviceID
	p.change(op, 409)
	i.Relays[0] = r
	f.host.ID = r.DeviceID
	if len(f.frames) != 0 {
		t.Fatal("dispatched without current approval")
	}
	p.change(op, 409)
	f.receipt = "active"
	for range 2 {
		if p.change(op, 200) != r.Node {
			t.Fatal("unexpected target")
		}
	}
	if len(f.frames) != 3 || f.key.Workspace != p.ws || f.key.ID != r.DeviceID || p.read().Networks[0].Relays[0].Enabled {
		t.Fatal("unexpected deployment or target")
	}
	for _, req := range f.frames {
		if !req.RootAccess || req.Content != p.ws || req.Action != "relay" || req.Destination != "install" || req.Target != r.Node || req.Payload != r.DeviceID {
			t.Fatalf("unexpected dispatch: %#v", req)
		}
	}
}
