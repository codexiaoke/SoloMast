package hostagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"solomast/internal/platform/meshspec"
)

func TestRelayQualityGrantScope(t *testing.T) {
	g := meshspec.Grant(testGrant(t))
	g.Peers = append(g.Peers, "tcp://127.0.0.1:12010", "tcp://127.0.0.1:12011")
	g.RelayIDs = []string{"east", "west"}
	for _, observe := range []bool{false, true} {
		env := g.RelayEnvironment([]string{"HOME=test"}, observe)
		if len(env) != 2 || env[0] != "HOME=test" || strings.Contains(env[1], g.Credential) || strings.Contains(env[1], g.Peers[0]) {
			t.Fatal("unexpected client policy scope")
		}
		var data struct {
			Relays  map[string]string
			Target  string
			Observe bool
		}
		raw, ok := strings.CutPrefix(env[1], "SOLOMAST_RELAY_POLICY=")
		if !ok || json.Unmarshal([]byte(raw), &data) != nil || data.Target != "10.65.0.2" || data.Observe != observe || len(data.Relays) != 2 || data.Relays["sm-east"] != g.Peers[1] || data.Relays["sm-west"] != g.Peers[2] {
			t.Fatal("policy did not match enrollment")
		}
	}
	for _, change := range []func(*meshspec.Grant){
		func(v *meshspec.Grant) { v.RelayIDs = nil },
		func(v *meshspec.Grant) { v.RelayIDs = v.RelayIDs[:1]; v.Peers = v.Peers[:2] },
		func(v *meshspec.Grant) { v.Peers = v.Peers[1:] },
		func(v *meshspec.Grant) { v.RelayIDs = []string{"east", "east"} },
		func(v *meshspec.Grant) { v.Peers = []string{g.Peers[0], g.Peers[1], g.Peers[1]} },
	} {
		bad := g
		change(&bad)
		if len(bad.RelayEnvironment(nil, true)) != 0 {
			t.Fatal("enabled comparison for an ambiguous grant")
		}
	}
}

func TestRelayQualityRequiresFreshMatchingRoute(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "relay-quality.json")
	path := NetworkPath{State: "relay", Hops: 2, Relay: "east"}
	const valid = `{"relay":"east","reason":"confirming","switches":2,"onward":true}`
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(valid)
	path.readQuality(dir, time.Now())
	if path.Quality == nil || *path.Quality != (RelayQuality{Reason: "confirming", Switches: 2, Onward: true}) {
		t.Fatal("missing quality decision")
	}
	path.readQuality(dir, time.Now().Add(10*time.Second))
	if path.Quality != nil {
		t.Fatal("stale decision")
	}
	for _, body := range []string{
		`{"relay":"east","reason":"steady"}`, valid[:24], valid + strings.Repeat(" ", 260),
		strings.Replace(valid, "east", "west", 1),
		strings.Replace(valid, "confirming", "private data", 1),
		strings.Replace(valid, "true", "null", 1),
		strings.Replace(valid, ":2", ":-1", 1),
	} {
		write(body)
		path.readQuality(dir, time.Now())
		if path.Quality != nil {
			t.Fatal("accepted an unrelated or malformed receipt")
		}
	}
	write(valid)
	path.State = "direct"
	path.readQuality(dir, time.Now())
	if path.Quality != nil {
		t.Fatal("exposed a relay decision on a direct route")
	}
}
