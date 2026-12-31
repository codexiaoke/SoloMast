package mesh

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"solomast/internal/platform/id"
)

func TestIssuerConfiguration(t *testing.T) {
	i := Issuer{Workspace: id.NewWorkspace(), Network: "home", CIDR: "10.60.0.0/24", Instance: uuid.NewString(), RPCPort: 15401, Peer: "tcp://relay.example:9888", Destination: "10.60.0.2:8800"}
	if !i.valid() {
		t.Fatal("valid issuer rejected")
	}
	for _, change := range []func(*Issuer){
		func(v *Issuer) { v.Peer = "tcp://user@relay.example:9888" },
		func(v *Issuer) { v.Destination = "10.61.0.2:8800" },
		func(v *Issuer) { v.Peer = "file:///tmp/input" },
		func(v *Issuer) { v.Network = "invalid\nnetwork" },
		func(v *Issuer) { v.RPCPort = 0 },
		func(v *Issuer) { v.Instance = "not-a-uuid" },
	} {
		candidate := i
		change(&candidate)
		if candidate.valid() {
			t.Fatal("invalid issuer accepted")
		}
	}
	duplicate := i
	duplicate.Workspace = id.NewWorkspace()
	data, err := json.Marshal([]Issuer{i, duplicate})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "issuers.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadIssuers(path); err == nil {
		t.Fatal("a dedicated issuer was assigned to two workspaces")
	}
}

func TestRelayConfiguration(t *testing.T) {
	i := Issuer{Workspace: id.NewWorkspace(), Network: "home", CIDR: "10.60.0.0/24", Instance: uuid.NewString(), RPCPort: 15401, Peer: "tcp://direct.example:9888", Destination: "10.60.0.2:8800"}
	r := Relay{ID: "east", Peer: "tcp://east.example:11010", Listen: "127.0.0.1:11010"}
	original := i.binding()
	i.Relays = []Relay{r}
	if !r.valid(i) || original != i.binding() {
		t.Fatal("relay configuration changed issuance identity")
	}
	for _, invalid := range []func(*Relay){
		func(r *Relay) { r.Peer = "tcp://user@east.example:11010" },
		func(r *Relay) { r.Node = "../east" },
		func(r *Relay) { r.Listen = "0.0.0.0:22" },
		func(r *Relay) { r.Upstream = "file:///untrusted" },
		func(r *Relay) { r.ID = "east\nwest" },
		func(r *Relay) { r.Peer = i.Peer },
		func(r *Relay) { r.Peer = "tcp://east.example:11010/extra" },
	} {
		bad := r
		invalid(&bad)
		if bad.valid(i) || bad.Binding(i) == r.Binding(i) {
			t.Fatal("unreviewed relay accepted")
		}
	}
	i.Relays = append(i.Relays, r)
	raw, _ := json.Marshal([]Issuer{i})
	path := filepath.Join(t.TempDir(), "relays.json")
	if os.WriteFile(path, raw, 0600) != nil {
		t.Fatal("writing fixture")
	}
	if _, err := LoadIssuers(path); err == nil {
		t.Fatal("duplicate relay accepted")
	}
}

func TestRelayNodeCannotMixEnforcementOrWorkspaces(t *testing.T) {
	ws := id.NewWorkspace()
	first := Issuer{Workspace: ws, Network: "home", CIDR: "10.72.0.0/24", Instance: uuid.NewString(), RPCPort: 14001, Peer: "tcp://issuer.example:11010", Destination: "10.72.0.2:80", Relays: []Relay{{ID: "first", Node: "east", Metered: true, Peer: "tcp://east.example:12001", Listen: "127.0.0.1:12001"}}}
	second := Issuer{Workspace: ws, Network: "work", CIDR: "10.73.0.0/24", Instance: uuid.NewString(), RPCPort: 14002, Peer: "tcp://issuer.example:11011", Destination: "10.73.0.2:80", Relays: []Relay{{ID: "second", Node: "east", Metered: true, Peer: "tcp://east.example:12002", Listen: "127.0.0.1:12002"}}}
	path := filepath.Join(t.TempDir(), "issuers.json")
	check := func(valid bool) {
		t.Helper()
		data, err := json.Marshal([]Issuer{first, second})
		if err != nil || os.WriteFile(path, data, 0600) != nil {
			t.Fatal("write node configuration")
		}
		if _, err := LoadIssuers(path); (err == nil) != valid {
			t.Fatal("unexpected node validation", err)
		}
	}
	check(true)
	first.Relays[0].DeviceID = id.NewDevice().String()
	check(false)
	second.Relays[0].DeviceID = first.Relays[0].DeviceID
	check(true)
	second.Relays[0].Node = "west"
	check(false)
	second.Relays[0].Node = "east"
	second.Workspace = id.NewWorkspace()
	check(false)
	second.Workspace = ws
	second.Relays[0].Metered = false
	check(false)
	second.Relays[0].Metered = true
	second.Relays[0].Node = ""
	check(false)
}
