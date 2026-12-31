package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"solomast/internal/httpapi/generated"
	"solomast/internal/mesh"
	"solomast/internal/platform/crypto"
)

func TestNetworkDeviceRoundTrip(t *testing.T) {
	bin := os.Getenv("SOLOMAST_TEST_MESH_CLIENT_DIR")
	if bin == "" || testing.Short() {
		t.Skip("set SOLOMAST_TEST_MESH_CLIENT_DIR to a directory containing device, solomast and easytier-core")
	}
	p := newMeshPanel(t)
	p.svc.Issuers = []mesh.Issuer{p.startIssuer(21), p.startIssuer(22)}
	dir, cli := p.startClient(bin)
	var localPorts, instances, members []string
	for index, issuer := range p.svc.Issuers {
		name := fmt.Sprintf("Network-%d", index)
		network := p.change(generated.NetworkChange{Action: "create", Name: name, Cidr: issuer.CIDR}, 200)
		code := strings.Fields(cli(true, "mesh", "request"))[2]
		member := p.change(generated.NetworkChange{Action: "invite", AllowTun: index == 1, Name: "Laptop", RequestCode: code, NetworkId: network, Hours: 1}, 200)
		ticket := p.ws + "." + member
		port := strconv.Itoa(int(meshPort(t)))
		cli(false, "mesh", "join", ticket, port)
		preview := cli(true, "mesh", "inspect", ticket, port)
		if strings.Contains(preview, "--tun approved") != (index == 1) {
			t.Fatal("wrong virtual interface approval")
		}
		if !strings.Contains(preview, issuer.Destination) || !strings.Contains(preview, name) {
			t.Fatal("wrong network preview")
		}
		instance := strings.Fields(preview)[0]
		cli(false, "mesh", "join", ticket, strconv.Itoa(int(meshPort(t))))
		saved := cli(true, "mesh", "join", ticket, port)
		if !strings.Contains(saved, "confirmed=true") || p.read().Members[0].State != "installed" {
			t.Fatal("missing installation receipt")
		}
		cli(false, "mesh", "join", ticket, port)
		info, err := os.Stat(filepath.Join(dir, "device-state", "network-grants", "mesh-"+instance+".json"))
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("missing private grant")
		}
		if !strings.Contains(cli(true, "mesh", "ls"), "disconnected") {
			t.Fatal("joined without local start consent")
		}
		if index == 0 {
			cli(false, "mesh", "connect", instance, "--tun")
		}
		cli(true, "mesh", "connect", instance)
		localPorts = append(localPorts, port)
		instances = append(instances, instance)
		members = append(members, member)
	}
	check := func(index int) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 7*time.Second)
		defer cancel()
		client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		for ctx.Err() == nil {
			r, _ := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+localPorts[index], nil)
			resp, err := client.Do(r)
			if err == nil {
				out, err := io.ReadAll(io.LimitReader(resp.Body, 128))
				_ = resp.Body.Close()
				if err != nil || string(out) != fmt.Sprintf("mesh-%d", 21+index) {
					t.Fatal("response crossed network boundary")
				}
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("authorized service unreachable")
	}
	check(0)
	check(1)
	cli(true, "mesh", "disconnect", instances[0])
	p.change(generated.NetworkChange{Action: "revoke", MemberId: members[0]}, 200)
	check(1)
	cli(true, "device", "unbind")
	if _, err := os.Stat(filepath.Join(dir, "device-state", "network-grants")); !os.IsNotExist(err) {
		t.Fatal("grants survived unbind")
	}
}

func (p *meshPanel) startClient(bin string) (string, func(bool, ...string) string) {
	t := p.t
	panel := httptest.NewTLSServer(p.api)
	t.Cleanup(panel.Close)
	cfg := map[string]any{"panelUrl": panel.URL, "hostRole": "dev_channel", "trustedFingerprints": map[string]string{panel.Listener.Addr().String(): crypto.LeafFingerprint(panel.Certificate().Raw)}}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("/tmp", "sm-net-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := os.WriteFile(filepath.Join(dir, "connection.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	env := []string{"HOME=" + dir, "TMPDIR=" + dir, "SOLOMAST_CONFIG_DIR=" + dir}
	daemon := exec.CommandContext(context.WithoutCancel(t.Context()), filepath.Join(bin, "device"))
	daemon.Env = env
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = daemon.Process.Signal(os.Interrupt); _ = daemon.Wait() })
	deadline := time.Now().Add(6 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "device.sock")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("device socket not ready")
		}
		time.Sleep(50 * time.Millisecond)
	}
	cli := func(success bool, args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, filepath.Join(bin, "solomast"), args...)
		command.Env = env
		out, err := command.CombinedOutput()
		if success != (err == nil) {
			t.Fatalf("unexpected CLI result for %s: %v %.145s", args[1], err, out)
		}
		return string(out)
	}
	return dir, cli
}
