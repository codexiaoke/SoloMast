package ingress

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"solomast/internal/appstore"
	"solomast/internal/devices"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/webspec"
)

type panelHost struct {
	Store
	local   devices.Host
	all     []Record
	actions []string
	plans   []webspec.Plan
	fail    string
	lock    string
}

func (f *panelHost) List(context.Context, appstore.Actor) ([]Record, error) { return f.all, nil }

func (f *panelHost) Write(_ context.Context, _ appstore.Actor, _ []Record, r Record, action string) error {
	if r.Operation == "" || r.ID != f.all[0].ID || r.State != "running" || f.fail == action {
		return Conflict()
	}
	if action == "finish" && r.Operation == f.lock {
		f.lock = ""
	} else if action == "panelProof" && f.lock == "" {
		f.lock = r.Operation
	} else {
		return Conflict()
	}
	return nil
}

type panelFleet struct{ f *panelHost }

func (p panelFleet) List(context.Context, string) ([]devices.Host, error) {
	return []devices.Host{p.f.local}, nil
}

func (p panelFleet) Operate(ctx context.Context, k devices.Key, in proto.Frame) (proto.Frame, error) {
	f := p.f
	if ctx.Err() != nil || f.lock == "" || k.ID != f.local.ID || !in.RootAccess || in.Action != "hosting" {
		return proto.Frame{}, Conflict()
	}
	f.actions = append(f.actions, in.Destination)
	if in.Destination == f.fail {
		return proto.Frame{}, Conflict()
	}
	if in.Destination == "inspect" && in.Target == f.all[0].ID {
		return proto.Frame{Content: "running", Revision: strconv.Itoa(f.all[0].Applied)}, nil
	}
	var plan webspec.Plan
	if err := json.Unmarshal(in.Data, &plan); err != nil || plan.CheckHTTPProofs() != nil {
		return proto.Frame{}, Conflict()
	}
	f.plans = append(f.plans, plan)
	return proto.Frame{Content: "ready"}, nil
}

func TestPanelGateway(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"openresty", "nginx", "no-site", "cancel", "proof", "clearProof", "inspect", "panelProof", "remote", "offline", "paused", "restricted", "disabled", "caddy", "different-port", "busy", "wrong-host"} {
		t.Run(tc, func(t *testing.T) {
			const host = "panel.example.org"
			key := id.NewDevice().String()
			f := &panelHost{fail: tc, local: devices.Host{ID: key, Local: true, Online: true, Snapshot: proto.Snapshot{Apps: true, RootAccess: true}}}
			gw := webspec.Spec{Kind: "gateway", DeviceID: key, Engine: "openresty", Port: 80}
			site := webspec.Spec{Kind: "site", DeviceID: key, Hosts: []string{host}, Ipv6: true}
			f.all = []Record{{ID: id.NewHosting(), Spec: gw, Active: gw, State: "running", Revision: 3, Applied: 2}, {ID: id.NewHosting(), Spec: webspec.Spec{Kind: "site", DeviceID: key, Hosts: []string{"draft.example.org"}}, Active: site, Revision: 6, Applied: 4}}
			wantID, wantRevision := f.all[1].ID, 4
			expected := []string{"inspect", "proof", "clearProof"}
			switch tc {
			case "nginx":
				f.all[0].Active.Engine = "nginx"
			case "no-site":
				f.all = f.all[:1]
				wantID, wantRevision = f.all[0].ID, 2
			case "cancel", "proof", "clearProof", "openresty":
			case "wrong-host", "inspect":
				expected = expected[:1]
			default:
				expected = nil
				switch tc {
				case "remote":
					f.local.Local = false
				case "offline":
					f.local.Online = false
				case "paused":
					f.local.Snapshot.Paused = true
				case "restricted":
					f.local.Snapshot.Apps = false
				case "disabled":
					f.all[0].State = "stopped"
				case "caddy":
					f.all[0].Active.Engine = "caddy"
				case "different-port":
					f.all[0].Active.Port = 8080
				case "busy":
					f.all[1].Operation = "applying"
					f.all[1].Updated = time.Now()
				}
			}
			s := Service{Store: f, Apps: &appstore.Service{Fleet: panelFleet{f}}}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			actor := appstore.Actor{Workspace: id.NewWorkspace(), User: id.NewUser()}
			issued := false
			issue := func(ctx context.Context, serve func([]webspec.HTTPProof) error) ([]byte, error) {
				issued = true
				h := host
				if tc == "wrong-host" {
					h = "other.example.org"
				}
				if err := serve([]webspec.HTTPProof{{Host: h, Token: "abcdefghijklmnop", Value: "abcdefghijklmnop.abcdefghijklmnop"}}); err != nil {
					return nil, err
				}
				if tc == "cancel" {
					cancel()
					return nil, ctx.Err()
				}
				return []byte("issued"), nil
			}
			got, err := s.WithPanelGateway(ctx, actor, host, issue)
			success := tc == "openresty" || tc == "nginx" || tc == "no-site"
			if (err == nil) != success || (success && string(got) != "issued") || (tc == "cancel" && !errors.Is(err, context.Canceled)) || f.lock != "" || !slices.Equal(f.actions, expected) || issued != (len(expected) > 1 || tc == "wrong-host") {
				t.Fatalf("result %q, err %v, lock %q, actions %v, ordered %t", got, err, f.lock, f.actions, issued)
			}
			for _, p := range f.plans {
				if p.ID != wantID || p.Revision != wantRevision || p.Spec.Ipv6 != (tc != "no-site") || p.Gateway.Engine != f.all[0].Active.Engine {
					t.Fatal("challenge did not use the applied site and gateway")
				}
			}
		})
	}
}

func TestPanelCertificateSuggestion(t *testing.T) {
	t.Parallel()
	ws := id.NewWorkspace()
	expired, soon, later := time.Now().Add(-time.Hour), time.Now().Add(time.Hour), time.Now().Add(5*time.Hour)
	eligible := func(host string, until *time.Time) Record {
		return Record{ID: id.NewHosting(), State: "saved", TLSExpires: until, Spec: webspec.Spec{
			Kind: "certificate", Type: "acme", AutoRenew: true, Hosts: []string{host},
		}}
	}
	host := "panel.example.org"
	busy, manual, upload := eligible(host, &later), eligible(host, &later), eligible(host, &later)
	busy.Operation = "renew"
	manual.Spec.AutoRenew = false
	upload.Spec.Type = "upload"
	f := &panelHost{all: []Record{busy, manual, upload, eligible(host, &expired), eligible(host, nil), eligible("*.other.org", &later)}}
	s := Service{Store: f}
	check := func(host, want string) {
		t.Helper()
		got, err := s.SuggestPanelCertificate(t.Context(), ws, host)
		if err != nil || got != want {
			t.Fatalf("host %q: got %q, %v; want %q", host, got, err, want)
		}
	}
	check(host, "")
	wildcard, exact, ip := eligible("*.example.org", &soon), eligible(host, &later), eligible("1.1.1.1", &later)
	f.all = append(f.all, wildcard, exact, ip)
	check(host, exact.ID)
	check("git.example.org", wildcard.ID)
	check("nested.git.example.org", "")
	check("1.1.1.1", ip.ID)
	check("1.0.0.1", "")
}
