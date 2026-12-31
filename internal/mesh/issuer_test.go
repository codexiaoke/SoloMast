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
