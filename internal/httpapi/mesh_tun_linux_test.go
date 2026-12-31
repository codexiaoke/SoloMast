package httpapi_test

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	api "solomast/internal/httpapi/generated"
	"solomast/internal/mesh"
)

func TestNetworkDeviceTun(t *testing.T) {
	bin := os.Getenv("SOLOMAST_TEST_MESH_CLIENT_DIR")
	if testing.Short() || bin == "" || os.Getenv("SOLOMAST_TEST_ISOLATED_TUN") != "1" {
		t.Skip("requires an isolated network namespace with /dev/net/tun and NET_ADMIN")
	}
	p := newMeshPanel(t)
	p.svc.Issuers = []mesh.Issuer{p.startIssuer(41), p.startIssuer(42)}
	_, cli := p.startClient(bin)
	var instances, interfaces []string
	for index, i := range p.svc.Issuers {
		network := p.change(api.NetworkChange{Action: "create", Name: i.Network, Cidr: i.CIDR}, 200)
		code := strings.Fields(cli(true, "mesh", "request"))[2]
		member := p.change(api.NetworkChange{Action: "invite", AllowTun: true, Name: "Linux", NetworkId: network, RequestCode: code, Hours: 1}, 200)
		ticket, port := p.ws+"."+member, strconv.Itoa(int(meshPort(t)))
		preview := cli(true, "mesh", "inspect", ticket, port)
		if !strings.Contains(preview, "--tun approved") {
			t.Fatal("missing tun approval")
		}
		cli(true, "mesh", "join", ticket, port)
		instance := strings.Fields(preview)[0]
		name := "sm" + strings.ReplaceAll(instance, "-", "")[:12]
		if !strings.Contains(cli(false, "mesh", "doctor", instance, "--p2p"), "noStun") {
			t.Fatal("doctor accepted P2P without STUN")
		}
		if !strings.Contains(cli(true, "mesh", "doctor", instance), "ready:") {
			t.Fatal("preflight did not confirm readiness")
		}
		if _, err := net.InterfaceByName(name); err == nil {
			t.Fatal("preflight created a virtual interface")
		}
		result := cli(true, "mesh", "connect", instance, "--tun")
		if !strings.Contains(cli(false, "mesh", "doctor", instance), "busy") {
			t.Fatal("preflight failed to detect an active instance")
		}
		if _, err := net.InterfaceByName(name); err != nil || !strings.Contains(result, name) {
			t.Fatalf("interface %d missing", index)
		}
		instances = append(instances, instance)
		interfaces = append(interfaces, name)
	}
	reach := func(index int) {
		t.Helper()
		url := "http://" + p.svc.Issuers[index].Destination
		for until := time.Now().Add(12 * time.Second); time.Now().Before(until); {
			if string(relayBody(t, url, time.Second)) == fmt.Sprintf("mesh-%d", 41+index) {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatal("target unreachable on network", index)
	}
	reach(0)
	reach(1)
	for k, instance := range instances {
		cli(true, "mesh", "disconnect", instance)
		if _, err := net.InterfaceByName(interfaces[k]); err == nil {
			t.Fatal("virtual interface survived disconnect")
		}
		if !strings.Contains(cli(true, "mesh", "doctor", instance), "ready:") {
			t.Fatal("preflight not ready after disconnect")
		}
		if k == 0 {
			reach(1)
		}
	}
}
