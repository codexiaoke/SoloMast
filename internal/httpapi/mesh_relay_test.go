package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	api "solomast/internal/httpapi/generated"
	"solomast/internal/mesh"
	"solomast/internal/platform/id"
)

// Only the direct connector uses this switch. Relay upstreams keep reaching the same service.
func directLink(t *testing.T, addr, target string) func() {
	return relayLink(t, addr, target, new(atomic.Int64))
}

type delayedWriter struct {
	ctx   context.Context
	conn  net.Conn
	delay *atomic.Int64
}

func (w delayedWriter) Write(buf []byte) (int, error) {
	if lag := time.Duration(w.delay.Load()); lag > 0 {
		select {
		case <-time.After(lag):
		case <-w.ctx.Done():
			return 0, w.ctx.Err()
		}
	}
	return w.conn.Write(buf)
}

func relayLink(t *testing.T, addr, target string, delay *atomic.Int64) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", addr)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			wg.Go(func() {
				defer func() { _ = c.Close() }()
				up, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp4", target)
				if err != nil {
					return
				}
				defer func() { _ = up.Close() }()
				stop := context.AfterFunc(ctx, func() { _ = up.Close(); _ = c.Close() })
				defer stop()
				wg.Go(func() { _, _ = io.Copy(delayedWriter{ctx, c, delay}, up); _ = c.Close() })
				_, _ = io.Copy(delayedWriter{ctx, up, delay}, c)
			})
		}
	})
	stop := func() { cancel(); _ = l.Close(); wg.Wait() }
	t.Cleanup(stop)
	return stop
}

func (p *meshPanel) launchRelay(bin string, slot mesh.Relay, secret string) {
	t := p.t
	t.Helper()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "issuer.json")
	key := filepath.Join(dir, "key")
	data, err := json.Marshal(p.svc.Issuers)
	if err != nil || os.WriteFile(cfg, data, 0600) != nil || os.WriteFile(key, []byte(secret), 0600) != nil {
		t.Fatal("write relay fixture")
	}
	p.runRelay(bin, dir, cfg, "SOLOMAST_MESH_RELAY_SECRET_FILE="+key, "SOLOMAST_MESH_RELAY_ID="+slot.ID)
}

func (p *meshPanel) runRelay(bin, dir, cfg string, options ...string) func() {
	t := p.t
	t.Helper()
	dsn, err := url.Parse(os.Getenv("SOLOMAST_TEST_DATABASE_URL"))
	if err != nil || dsn.Host == "" {
		t.Fatal("expected a PostgreSQL test URL")
	}
	dsn.Path = "/" + p.pool.Config().ConnConfig.Database
	cmd := exec.CommandContext(context.WithoutCancel(t.Context()), filepath.Join(bin, "mesh-relay"))
	for _, option := range options {
		if strings.HasPrefix(option, "NOTIFY_SOCKET=") {
			cmd.Args = append(cmd.Args, "--managed")
		}
	}
	cmd.Dir = dir
	cmd.Env = append([]string{"HOME=" + dir, "TMPDIR=" + dir, "SOLOMAST_DATABASE_URL=" + dsn.String(), "SOLOMAST_MESH_ISSUERS=" + cfg, "SOLOMAST_EASYTIER_CORE=" + filepath.Join(bin, "easytier-core")}, options...)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop := sync.OnceFunc(func() { _ = cmd.Process.Signal(os.Interrupt); _ = cmd.Wait() })
	t.Cleanup(stop)
	return stop
}

func (p *meshPanel) changeRelay(id string, enabled bool, want int) {
	t := p.t
	t.Helper()
	for _, n := range p.read().Networks {
		for _, r := range n.Relays {
			if r.Id != id {
				continue
			}
			op := api.NetworkChange{Action: "disableRelay", NetworkId: n.Id, RelayId: id, Version: r.Version, Binding: r.Binding}
			if enabled {
				op.Action = "enableRelay"
			}
			p.change(op, want)
			return
		}
	}
	t.Fatal("missing slot", id)
}

func (p *meshPanel) waitRelay(id, state string) {
	p.t.Helper()
	var actual api.ManagedRelayState
	for deadline := time.Now().Add(12 * time.Second); time.Now().Before(deadline); {
		for _, n := range p.read().Networks {
			for _, r := range n.Relays {
				if r.Id == id {
					actual = r.State
					if string(actual) == state {
						return
					}
				}
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	p.t.Fatalf("slot %s: expected %s got %s", id, state, actual)
}

func TestNetworkRelayControl(t *testing.T) {
	p := newMeshPanel(t)
	i := &p.svc.Issuers[0]
	slot := mesh.Relay{ID: "east", Listen: "127.0.0.1:23001", Peer: "tcp://east.example:23001"}
	i.Relays = []mesh.Relay{slot}
	n := p.change(api.NetworkChange{Action: "create", Name: "Lab", Cidr: i.CIDR}, 200)
	op := api.NetworkChange{Action: "enableRelay", NetworkId: n, RelayId: slot.ID, Binding: "unreviewed"}
	p.change(op, 409)
	op.Binding = slot.Binding(*i)
	p.change(op, 200)
	p.change(op, 409)
	p.waitRelay("east", "pending")
	if _, err := p.pool.Exec(t.Context(), `UPDATE mesh.relays SET updated_at=now()-interval '1 minute' WHERE workspace_id=$1`, p.ws); err != nil {
		t.Fatal(err)
	}
	p.waitRelay("east", "offline")
	i.Relays = nil
	p.waitRelay("east", "mismatch")
	p.changeRelay("east", false, 200)
	p.change(api.NetworkChange{Action: "remove", NetworkId: n}, 409)
}

func TestNetworkRelayFailover(t *testing.T) {
	bin := os.Getenv("SOLOMAST_TEST_MESH_CLIENT_DIR")
	if bin == "" || testing.Short() {
		t.Skip("set SOLOMAST_TEST_MESH_CLIENT_DIR with the relay, device and CLI binaries")
	}
	p := newMeshPanel(t)
	i, secret := p.startIssuerWithSecret(24)
	upstream := i.Peer
	direct := fmt.Sprintf("127.0.0.1:%d", meshPort(t))
	target := strings.TrimPrefix(upstream, "tcp://")
	cut := directLink(t, direct, target)
	i.Peer = "tcp://" + direct
	for _, id := range []string{"east", "west"} {
		listen := fmt.Sprintf("127.0.0.1:%d", meshPort(t))
		i.Relays = append(i.Relays, mesh.Relay{ID: id, Peer: "tcp://" + listen, Listen: listen, Upstream: upstream})
	}
	p.svc.Issuers = []mesh.Issuer{i}
	n := p.change(api.NetworkChange{Action: "create", Name: "Transit", Cidr: i.CIDR}, 200)
	for _, slot := range i.Relays {
		p.launchRelay(bin, slot, secret)
		p.changeRelay(slot.ID, true, 200)
	}
	for _, slot := range i.Relays {
		p.waitRelay(slot.ID, "listening")
	}
	p.change(api.NetworkChange{Action: "remove", NetworkId: n}, 409)
	_, cli := p.startClient(bin)
	code := strings.Fields(cli(true, "mesh", "request"))[2]
	m := p.change(api.NetworkChange{Action: "invite", NetworkId: n, Name: "Laptop", RequestCode: code, Hours: 1}, 200)
	ticket := p.ws + "." + m
	port := strconv.Itoa(int(meshPort(t)))
	view := cli(true, "mesh", "inspect", ticket, port)
	if !strings.Contains(view, "relays=2") {
		t.Fatal("missing approved relay candidates")
	}
	instance := strings.Fields(view)[0]
	cli(true, "mesh", "join", ticket, port)
	cli(true, "mesh", "connect", instance, "--observe")
	client := &http.Client{Timeout: 900 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true}}
	check := func(want string) string {
		t.Helper()
		var last string
		for until := time.Now().Add(32 * time.Second); time.Now().Before(until); {
			last = cli(true, "mesh", "ls")
			if strings.Contains(last, "path="+want) {
				req, _ := http.NewRequestWithContext(t.Context(), "GET", "http://127.0.0.1:"+port, nil)
				resp, err := client.Do(req)
				if err != nil && want == "unreachable" {
					t.Log("no route; service unavailable")
					return last
				}
				if err == nil {
					data, readErr := io.ReadAll(io.LimitReader(resp.Body, 100))
					_ = resp.Body.Close()
					if readErr == nil && string(data) == "mesh-24" && want != "unreachable" && strings.Contains(last, "next-hop=") {
						t.Log(strings.TrimSpace(strings.Split(last, "\n")[1]), "echo OK")
						return last
					}
				}
			}
			time.Sleep(350 * time.Millisecond)
		}
		t.Fatalf("expected %s with matching echo, saw %s", want, last)
		return ""
	}
	check("direct")
	cut()
	via := check("relay")
	first, second := "east", "west"
	if strings.Contains(via, "relay=west") {
		first, second = second, first
	}
	if !strings.Contains(via, "relay="+first) {
		t.Fatal("unrecognized relay")
	}
	p.changeRelay(first, false, 200)
	p.waitRelay(first, "stopped")
	check("relay hops=2 relay=" + second)
	p.changeRelay(second, false, 200)
	p.waitRelay(second, "stopped")
	check("unreachable")
	p.changeRelay(first, true, 200)
	p.waitRelay(first, "listening")
	check("relay hops=2 relay=" + first)
	directLink(t, direct, target)
	check("direct")
	p.changeRelay(first, false, 200)
	p.waitRelay(first, "stopped")
	check("direct")
	cli(true, "mesh", "disconnect", instance)
	p.change(api.NetworkChange{Action: "revoke", MemberId: m}, 200)
	p.change(api.NetworkChange{Action: "remove", NetworkId: n}, 200)
}

func TestNetworkRelayNode(t *testing.T) {
	t.Run("manual", func(t *testing.T) { verifyNode(t, false) })
	t.Run("paired", func(t *testing.T) { verifyNode(t, true) })
}

func verifyNode(t *testing.T, paired bool) {
	bin := os.Getenv("SOLOMAST_TEST_MESH_CLIENT_DIR")
	if bin == "" || testing.Short() {
		t.Skip("set SOLOMAST_TEST_MESH_CLIENT_DIR for managed relay processes")
	}
	p := newMeshPanel(t)
	dir := t.TempDir()
	keys := filepath.Join(dir, "keys")
	if err := os.Mkdir(keys, 0700); err != nil {
		t.Fatal(err)
	}
	p.svc.Issuers = nil
	device := ""
	if paired {
		device = id.NewDevice().String()
	}
	for k, name := range []string{"home", "office"} {
		i, secret := p.startIssuerWithSecret(25 + k)
		listen := fmt.Sprintf("127.0.0.1:%d", meshPort(t))
		i.Relays = []mesh.Relay{{ID: name, Node: "east", DeviceID: device, Listen: listen, Peer: "tcp://" + listen}}
		p.svc.Issuers = append(p.svc.Issuers, i)
		if os.WriteFile(filepath.Join(keys, i.Instance+".key"), []byte(secret), 0600) != nil {
			t.Fatal("write fixture")
		}
		p.change(api.NetworkChange{Action: "create", Name: name, Cidr: i.CIDR}, 200)
	}
	cfg := filepath.Join(dir, "issuers.json")
	data, err := json.Marshal(p.svc.Issuers)
	if err != nil || os.WriteFile(cfg, data, 0600) != nil {
		t.Fatal("write node fixture")
	}
	options := []string{"SOLOMAST_MESH_NODE=east", "SOLOMAST_MESH_RELAY_SECRETS_DIR=" + keys}
	var notify net.PacketConn
	if paired {
		// Keep the real Unix datagram exchange, without changing the host service manager.
		temp, err := os.MkdirTemp("", "sm-notify-")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.RemoveAll(temp) }()
		path := filepath.Join(temp, "ready")
		notify, err = (&net.ListenConfig{}).ListenPacket(t.Context(), "unixgram", path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = notify.Close() }()
		options = append(options, "NOTIFY_SOCKET="+path, "SOLOMAST_MESH_WORKSPACE_ID="+p.ws, "SOLOMAST_MESH_DEVICE_ID="+device)
	}
	p.runRelay(bin, dir, cfg, options...)
	if notify != nil {
		_ = notify.SetReadDeadline(time.Now().Add(8 * time.Second))
		var buf [32]byte
		n, _, err := notify.ReadFrom(buf[:])
		if err != nil || string(buf[:n]) != "READY=1" {
			t.Fatal("missing service readiness notification", err)
		}
	}
	for _, n := range p.read().Networks {
		if len(n.Relays) != 1 || n.Relays[0].Node != "east" {
			t.Fatal("wrong node")
		}
		p.changeRelay(n.Relays[0].Id, true, 200)
	}
	p.waitRelay("home", "listening")
	p.waitRelay("office", "listening")
	p.changeRelay("office", false, 200)
	p.waitRelay("office", "stopped")
	for k, i := range p.svc.Issuers {
		c, err := (&net.Dialer{Timeout: time.Second}).DialContext(t.Context(), "tcp", i.Relays[0].Listen)
		if err == nil {
			_ = c.Close()
		}
		if (err == nil) != (k == 0) {
			t.Fatal("wrong listener after stopping office")
		}
	}
	p.changeRelay("home", false, 200)
	p.waitRelay("home", "stopped")
}
