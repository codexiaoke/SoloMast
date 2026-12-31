package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	api "solomast/internal/httpapi/generated"
	"solomast/internal/mesh"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

func meshPort(t *testing.T) uint16 {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	_, p, _ := net.SplitHostPort(l.Addr().String())
	port, _ := strconv.ParseUint(p, 10, 16)
	return uint16(port)
}

func (p *meshPanel) startIssuer(index int) mesh.Issuer {
	i, _ := p.startIssuerWithSecret(index)
	return i
}

func (p *meshPanel) startIssuerWithSecret(index int) (mesh.Issuer, string) {
	t := p.t
	t.Helper()
	bin := os.Getenv("SOLOMAST_TEST_EASYTIER_DIR")
	if bin == "" || testing.Short() {
		t.Skip("set SOLOMAST_TEST_EASYTIER_DIR to run the real issuer")
	}
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/bulk" {
			_, _ = w.Write(make([]byte, 2<<20))
			return
		}
		_, _ = fmt.Fprintf(w, "mesh-%d", index)
	}))
	t.Cleanup(app.Close)
	_, port, _ := net.SplitHostPort(app.Listener.Addr().String())
	dir := t.TempDir()
	i := mesh.Issuer{Workspace: id.WorkspaceID(p.ws), Network: fmt.Sprintf("lab-%d", index), CIDR: fmt.Sprintf("10.89.%d.0/24", index), Instance: uuid.NewString(), Peer: fmt.Sprintf("tcp://127.0.0.1:%d", meshPort(t)), RPCPort: meshPort(t), Destination: fmt.Sprintf("10.89.%d.2:%s", index, port)}
	secret, err := crypto.RandomToken(32)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "peer.toml")
	cfg := fmt.Sprintf(`instance_id = "%s"
listeners = ["%s"]
ipv4 = "10.89.%d.2/24"
stun_servers = []
stun_servers_v6 = []
tcp_stun_servers = []
tcp_whitelist = ["%s"]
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
`, i.Instance, i.Peer, index, port, filepath.Join(dir, "members.json"), i.Network, secret)
	if err := os.WriteFile(path, []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	rpc := fmt.Sprintf("127.0.0.1:%d", i.RPCPort)
	proc := exec.CommandContext(t.Context(), filepath.Join(bin, "easytier-core"), "--state-dir", dir, "--rpc-portal", rpc, "--rpc-portal-whitelist", "127.0.0.1/32", "-c", path)
	proc.Dir = dir
	proc.Env = []string{"HOME=" + dir, "TMPDIR=" + dir}
	if err := proc.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proc.Process.Kill(); _ = proc.Wait() })
	p.svc.CLI = filepath.Join(bin, "easytier-cli")
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		time.Sleep(80 * time.Millisecond)
		if exec.CommandContext(ctx, p.svc.CLI, "-p", rpc, "-i", i.Instance, "-o", "json", "credential", "list").Run() == nil {
			return i, secret
		}
	}
	t.Fatal("issuer not ready")
	return i, secret
}

func TestNetworkIssuer(t *testing.T) {
	p := newMeshPanel(t)
	i := p.startIssuer(21)
	data, err := json.Marshal([]mesh.Issuer{i})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "issuers.json")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if p.svc.Issuers, err = mesh.LoadIssuers(path); err != nil {
		t.Fatal(err)
	}
	n := p.change(api.NetworkChange{Action: "create", Name: "Home", Cidr: i.CIDR}, 200)
	token, _ := crypto.RandomToken(32)
	m := p.change(api.NetworkChange{Action: "invite", Name: "Laptop", NetworkId: n, RequestCode: crypto.HashToken(token), Hours: 1}, 200)
	first := p.enroll(m, token, "claim", 200)
	retry := p.enroll(m, token, "claim", 200)
	if first.Credential == "" || first.Credential != retry.Credential || first.ValidUntil != retry.ValidUntil || first.State != "issued" {
		t.Fatal("retry rotated the identity or changed the deadline")
	}
	p.enroll(m, token, "confirm", 200)
	p.enroll(m, token, "confirm", 200)
	p.enroll(m, token, "claim", 409)
	if p.read().Members[0].State != "installed" {
		t.Fatal("missing device receipt")
	}
	cli := p.svc.CLI
	p.svc.CLI = ""
	p.change(api.NetworkChange{Action: "revoke", MemberId: m}, 409)
	if p.read().Members[0].State != "revoking" {
		t.Fatal("failed revoke was marked complete")
	}
	p.enroll(m, token, "inspect", 403)
	p.svc.CLI = cli
	p.change(api.NetworkChange{Action: "revoke", MemberId: m}, 200)
	if p.read().Members[0].State != "revoked" {
		t.Fatal("missing revoke receipt")
	}
}
