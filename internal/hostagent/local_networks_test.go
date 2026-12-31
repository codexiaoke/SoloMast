package hostagent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"solomast/internal/platform/meshspec"
)

func saveMeshGrant(t *testing.T, dir string, g meshGrant) {
	t.Helper()
	path := filepath.Join(dir, "network-grants", "mesh-"+g.InstanceID+".json")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	s := &LocalControlServer{stateDir: dir}
	if err := s.installGrant(g); err != nil {
		t.Fatal(err)
	}
}

func testGrant(t *testing.T) meshGrant {
	t.Helper()
	return meshGrant{PanelURL: "https://panel.test", InstanceID: uuid.NewString(), Label: "Development", Network: "development", Address: "10.65.0.1/24",
		Credential: base64.StdEncoding.EncodeToString([]byte(randomHex(16))), Peers: []string{"tcp://127.0.0.1:12000"}, LocalPort: 12001, Destination: "10.65.0.2:8080", ValidUntil: time.Now().Add(time.Hour)}
}

func TestNetworkGrantScopeAndRedaction(t *testing.T) {
	dir := t.TempDir()
	g := testGrant(t)
	s := NewLocalControlServer(nil, NewPolicyStore(PolicySnapshot{}), "", dir, "test", HostRoleDevChannel)
	s.SetInitialPanelURL(g.PanelURL)
	h := s.Handler()
	saveMeshGrant(t, dir, g)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", "/v1/networks", nil))
	if !strings.Contains(w.Body.String(), g.InstanceID) || strings.Contains(w.Body.String(), g.Credential) || strings.Contains(w.Body.String(), g.Peers[0]) {
		t.Fatal("missing profile or sensitive data in network listing")
	}
	for _, change := range []func(*meshGrant){
		func(v *meshGrant) { v.PanelURL = "https://other.test" },
		func(v *meshGrant) { v.ValidUntil = time.Now().Add(-time.Second) },
		func(v *meshGrant) { v.Peers = []string{"file:///tmp/untrusted"} },
		func(v *meshGrant) { v.Credential = "invalid" },
		func(v *meshGrant) { v.Destination = "10.100.1.1:3000" },
		func(v *meshGrant) { v.Destination = "127.0.0.1:3000" },
		func(v *meshGrant) { v.LocalPort = 1 },
	} {
		v := g
		change(&v)
		saveMeshGrant(t, dir, v)
		previewRequest(t, h, "POST", "/v1/networks/"+g.InstanceID+"/connection", "", 403)
	}
	if _, ok := s.networkProfile("../invalid", g.PanelURL); ok {
		t.Fatal("accepted invalid instance")
	}
}

func TestNetworkWorkerExpiryAndStaleSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewLocalControlServer(nil, NewPolicyStore(PolicySnapshot{}), "", "", "test", HostRoleDevChannel)
		worker := func(ctx context.Context, ready chan<- struct{}) { ready <- struct{}{}; <-ctx.Done() }
		a := LocalShare{ID: "a", Kind: "mesh", LocalTarget: "127.0.0.1:12200"}
		b := LocalShare{ID: "b", Kind: "mesh", LocalTarget: "127.0.0.1:12201"}
		old, err := s.startShare(t.Context(), a, 0, time.Now().Add(time.Minute), worker)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.startShare(t.Context(), b, 0, time.Now().Add(time.Hour), worker); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if got := s.snapshotStatus(); got.ActiveShares != 1 || got.Shares[0].ID != "b" {
			t.Fatalf("wrong shares after expiry: %v", got.Shares)
		}
		if _, err := s.startShare(t.Context(), a, 0, time.Now().Add(time.Hour), worker); err != nil {
			t.Fatal(err)
		}
		s.removeFinished(a.ID, old.run)
		if s.snapshotStatus().ActiveShares != 2 {
			t.Fatal("old completion removed the new connection")
		}
		s.stopShares()
		if s.snapshotStatus().ActiveShares != 0 {
			t.Fatal("shares survived daemon shutdown")
		}
	})
}

func startMeshPeer(t *testing.T, dir, bin string, index int) meshGrant {
	t.Helper()
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprintf(w, "network-%d", index) }))
	t.Cleanup(app.Close)
	g := testGrant(t)
	g.Network = fmt.Sprintf("lab-%d", index)
	g.Address = fmt.Sprintf("10.198.%d.1/24", index)
	g.Destination = fmt.Sprintf("10.198.%d.2:%d", index, tcpPort(t, app.Listener.Addr()))
	g.LocalPort = uint16(loopbackPort(t))
	g.Peers = []string{fmt.Sprintf("tcp://127.0.0.1:%d", loopbackPort(t))}
	rpc := fmt.Sprintf("127.0.0.1:%d", loopbackPort(t))
	cfg := fmt.Sprintf(`instance_id = "%s"
listeners = ["%s"]
ipv4 = "10.198.%d.2/24"
stun_servers = []
stun_servers_v6 = []
tcp_stun_servers = []
tcp_whitelist = ["%d"]
udp_whitelist = ["0"]
credential_file = "%s"
[network_identity]
network_name = "%s"
network_secret = "%s"
[secure_mode]
enabled = true
[flags]
no_tun = true
bind_device = false
enable_ipv6 = false
disable_upnp = true
disable_p2p = true
disable_udp_hole_punching = true
disable_tcp_hole_punching = true
disable_relay_data = true
`, uuid.NewString(), g.Peers[0], index, tcpPort(t, app.Listener.Addr()), filepath.Join(dir, "members.json"), g.Network, randomHex(32))
	path := filepath.Join(dir, "server.toml")
	if err := os.WriteFile(path, []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	core := exec.CommandContext(t.Context(), filepath.Join(bin, "easytier-core"), "--state-dir", dir, "--rpc-portal", rpc, "--rpc-portal-whitelist", "127.0.0.1/32", "-c", path)
	core.Env = []string{"HOME=" + dir, "TMPDIR=" + dir}
	core.Dir = dir
	if err := core.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = core.Process.Kill(); _ = core.Wait() })
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		time.Sleep(100 * time.Millisecond)
		cli := exec.CommandContext(ctx, filepath.Join(bin, "easytier-cli"), "-p", rpc, "-o", "json", "credential", "generate", "--ttl", "120", "--reusable", "false")
		cli.Env = core.Env
		var result struct {
			Credential string `json:"credential_secret"`
		}
		if data, err := cli.Output(); err == nil && json.Unmarshal(data, &result) == nil && result.Credential != "" {
			g.Credential = result.Credential
			g.ValidUntil = time.Now().Add(100 * time.Second)
			return g
		}
	}
	t.Fatal("test peer did not issue a credential")
	return g
}

func TestTwoNetworksWithRealEasyTier(t *testing.T) {
	bin := os.Getenv("SOLOMAST_TEST_EASYTIER_DIR")
	if testing.Short() || bin == "" {
		t.Skip("set SOLOMAST_TEST_EASYTIER_DIR to the EasyTier binary directory")
	}
	dir := t.TempDir()
	s := NewLocalControlServer(nil, NewPolicyStore(PolicySnapshot{}), "", dir, "test", HostRoleDevChannel)
	s.meshPath = filepath.Join(bin, "easytier-core")
	s.SetInitialPanelURL("https://panel.test")
	defer s.stopShares()
	h := s.Handler()
	var networks []meshGrant
	for i := 21; i <= 22; i++ {
		g := startMeshPeer(t, t.TempDir(), bin, i)
		saveMeshGrant(t, dir, g)
		networks = append(networks, g)
		options := ""
		if i == 21 {
			options = `{"observe":true}`
		}
		previewRequest(t, h, "POST", "/v1/networks/"+g.InstanceID+"/connection", options, 201)
	}
	check := func(i int, want bool) {
		t.Helper()
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
		defer cancel()
		for ctx.Err() == nil {
			r, _ := http.NewRequestWithContext(ctx, "GET", "http://"+networks[i].share().LocalTarget, nil)
			res, err := client.Do(r)
			if err == nil {
				data, e := io.ReadAll(io.LimitReader(res.Body, 128))
				_ = res.Body.Close()
				if !want || e != nil || string(data) != fmt.Sprintf("network-%d", 21+i) {
					t.Fatal("unexpected service or stale connection")
				}
				return
			}
			if !want {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("unreachable network %d", i)
	}
	check(0, true)
	check(1, true)
	deadline := time.Now().Add(8 * time.Second)
	for {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), "GET", "/v1/networks", nil))
		var out struct{ Networks []LocalNetwork }
		if json.Unmarshal(rec.Body.Bytes(), &out) != nil || len(out.Networks) != 2 {
			t.Fatal("invalid profile list")
		}
		seen := false
		for _, n := range out.Networks {
			if n.ID == networks[1].InstanceID && n.Path != nil {
				t.Fatal("unrequested route inspection")
			}
			if n.ID == networks[0].InstanceID && n.Path != nil && n.Path.State == "direct" && n.Path.NextHopMS > 0 {
				seen = true
			}
		}
		if seen {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("missing direct route and next-hop latency")
		}
		time.Sleep(100 * time.Millisecond)
	}
	previewRequest(t, h, "POST", "/v1/networks/"+networks[0].InstanceID+"/connection", "", 409)
	previewRequest(t, h, "DELETE", "/v1/shares/"+networks[0].InstanceID, "", 200)
	check(0, false)
	check(1, true)
	previewRequest(t, h, "POST", "/v1/networks/"+networks[0].InstanceID+"/connection", "", 201)
	check(0, true)
	previewRequest(t, h, "POST", "/v1/emergency/unbind", "", 200)
	check(0, false)
	check(1, false)
}

func TestRouteProjections(t *testing.T) {
	g := testGrant(t)
	g.RelayIDs = []string{"east"}
	zero, one, two := 0, 1, 2
	self := coreRoute{Hops: &zero, Hostname: meshspec.Grant(g).Hostname(), IPv4: g.Address}
	relay := coreRoute{Hops: &two, IPv4: "10.65.0.2/24", Next: "sm-east", Latency: 5.6}
	direct := coreRoute{Hops: &one, IPv4: relay.IPv4, Next: "DIRECT"}
	other := relay
	other.Next = "unverified.example"
	for _, tc := range []struct {
		rows       []coreRoute
		state, via string
	}{
		{nil, "unknown", ""},
		{[]coreRoute{self}, "unreachable", ""},
		{[]coreRoute{relay}, "unknown", ""},
		{[]coreRoute{self, relay}, "relay", "east"},
		{[]coreRoute{self, other}, "relay", ""},
		{[]coreRoute{self, direct}, "direct", ""},
		{[]coreRoute{self, direct, relay}, "unknown", ""},
	} {
		if p := g.route(tc.rows); p.State != tc.state || p.Relay != tc.via {
			t.Fatal(p)
		}
	}
	now := time.Now()
	p := g.route([]coreRoute{self, relay}).observed(nil, now)
	relay.Latency = 9
	q := g.route([]coreRoute{self, relay}).observed(p, now.Add(time.Second))
	r := g.route([]coreRoute{self, direct}).observed(q, now.Add(2*time.Second))
	if p.ChangedAt != q.ChangedAt || !r.ChangedAt.After(q.ChangedAt) || r.NextHopMS != 0 || q.NextHopMS != 9 {
		t.Fatal("path change or sample incorrectly attributed")
	}
}

func TestNetworkDiscoveryOptIn(t *testing.T) {
	g := testGrant(t)
	dir := t.TempDir()
	s := NewLocalControlServer(nil, NewPolicyStore(PolicySnapshot{}), "", dir, "test", HostRoleDevChannel)
	s.SetInitialPanelURL(g.PanelURL)
	saveMeshGrant(t, dir, g)
	previewRequest(t, s.Handler(), "POST", "/v1/networks/"+g.InstanceID+"/connection", `{"p2p":true}`, 403)
	for _, endpoint := range []string{"127.0.0.1:3478", "10.1.1.2:3478", "169.254.169.254:80", "example.org:3478", "192.0.2.1:0", "224.0.0.1:3478"} {
		g.STUNServers = []string{"10.1.1.2:3478", endpoint}
		if meshspec.Grant(g).Valid() {
			t.Fatalf("accepted invalid STUN server %s", endpoint)
		}
	}
	g.STUNServers = []string{"192.0.2.1:3478", "192.0.2.2:3478"}
	if !meshspec.Grant(g).Valid() {
		t.Fatal("rejected valid servers")
	}
	for _, enabled := range []bool{false, true} {

		raw, err := meshspec.Grant(g).Config(false, enabled)
		if err != nil || strings.Contains(string(raw), "192.0.2.1:3478") != enabled || strings.Contains(string(raw), "disable_udp_hole_punching = true") == enabled || !strings.Contains(string(raw), "disable_tcp_hole_punching = true") {
			t.Fatal("unexpected discovery settings")
		}
	}
}

func TestTunRequiresSeparateApproval(t *testing.T) {
	dir := t.TempDir()
	g := testGrant(t)
	s := NewLocalControlServer(nil, NewPolicyStore(PolicySnapshot{}), "", dir, "test", HostRoleDevChannel)
	s.SetInitialPanelURL(g.PanelURL)
	h := s.Handler()
	saveMeshGrant(t, dir, g)
	path := "/v1/networks/" + g.InstanceID + "/connection"
	previewRequest(t, h, "POST", path, `{"tun":true}`, 403)
	g.AllowTun = true
	saveMeshGrant(t, dir, g)
	previewRequest(t, h, "POST", path, `{"tun":true,"observe":true}`, 403)
	plain, err := meshspec.Grant(g).Config(false, false)
	if err != nil || !strings.Contains(string(plain), "no_tun = true") || !strings.Contains(string(plain), "port_forward") {
		t.Fatal("approval silently enabled a TUN device")
	}

	raw, err := meshspec.Grant(g).Config(true, false)
	if err != nil || !strings.Contains(string(raw), "no_tun = false") || !strings.Contains(string(raw), "routes = []") || !strings.Contains(string(raw), meshspec.Grant(g).InterfaceName()) || strings.Contains(string(raw), "port_forward") {
		t.Fatal("incorrect TUN config")
	}
	if !sameSubnet(g.Address, "10.65.0.8/24") || !sameSubnet(g.Address, "10.0.0.0/8") || sameSubnet(g.Address, "10.65.1.0/24") {
		t.Fatal("incorrect route overlap")
	}
}
