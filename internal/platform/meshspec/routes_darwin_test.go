package meshspec

import (
	"net"
	"net/netip"
	"testing"
)

func TestMeshDarwinRoutes(t *testing.T) {
	if checkRoutes(netip.MustParsePrefix("127.0.0.1/24"), 0) != TunnelConflict {
		t.Fatal("loopback overlap accepted")
	}
	// The real machine can legitimately have no free private subnet under a VPN.
	prefix := netip.MustParsePrefix("10.89.219.3/24")
	guard := routeGuard{prefix: prefix}
	if !guard.accept(netip.MustParsePrefix("0.0.0.0/0"), 1) || !guard.accept(netip.MustParsePrefix("192.168.1.0/24"), 1) || guard.accept(netip.MustParsePrefix("8.0.0.0/5"), 2) {
		t.Fatal("incorrect preflight overlap check")
	}
	guard.index = 8
	if guard.accept(prefix, 7) || !guard.accept(prefix, 8) || !guard.found {
		t.Fatal("accepted route on the wrong interface")
	}
	if checkRoutes(prefix, 0) != TunnelReady {
		t.Log("local routes already cover the test subnet")
	}
}

func TestMeshInterfaceSelection(t *testing.T) {
	c := InterfaceCheck{previous: map[int]string{1: "utun1"}}
	iface := net.Interface{Index: 1, Name: "utun1", Flags: net.FlagUp | net.FlagPointToPoint}
	if c.candidate(iface) {
		t.Fatal("claimed an existing interface")
	}
	iface.Index, iface.Name = 2, "utun42"
	if !c.candidate(iface) {
		t.Fatal("rejected dynamic interface")
	}
	iface.Name = "en0"
	if c.candidate(iface) {
		t.Fatal("accepted physical adapter")
	}
}
