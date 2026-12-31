package helper

import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"solomast/internal/platform/meshspec"
)

func TestMeshDarwinRoutes(t *testing.T) {
	if checkRoutes(netip.MustParsePrefix("127.0.0.1/24"), 0) {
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
	if !checkRoutes(prefix, 0) {
		t.Log("local routes already cover the test subnet")
	}
}

func TestMeshPeerIdentity(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := exec.CommandContext(t.Context(), "/usr/bin/codesign", "-dvvv", exe).CombinedOutput()
	if err != nil {
		t.Skip("test executable is not signed")
	}
	_, after, ok := strings.Cut(string(data), "\nCDHash=")
	if !ok {
		t.Fatal("no CodeDirectory hash")
	}
	hash, _, _ := strings.Cut(after, "\n")
	dir, err := os.MkdirTemp("", "peer")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "s")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ln, err := (&net.ListenConfig{}).Listen(ctx, "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	c, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	peer, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = peer.Close() }()
	s := meshService{owner: strconv.Itoa(os.Getuid()) + " " + hash}
	if !s.verifyAgent(ctx, peer) {
		t.Fatal("did not recognize the approved peer")
	}
	s.owner = strconv.Itoa(os.Getuid()) + " " + strings.Repeat("0", 40)
	if s.verifyAgent(ctx, peer) {
		t.Fatal("accepted a different signature")
	}
}

func TestMeshInterfaceSelection(t *testing.T) {
	c := interfaceCheck{previous: map[int]string{1: "utun1"}}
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

func TestMeshLocalApproval(t *testing.T) {
	s := meshService{base: t.TempDir()}
	g := meshspec.Grant{InstanceID: "e574d315-798e-4161-ad53-4d694bf8dd21", Address: "10.89.73.3/24", AllowTun: true, ValidUntil: time.Now().Add(time.Hour), Credential: strings.Repeat("A", 43) + "=", Network: "lab", Label: "test", LocalPort: 18080, Peers: []string{"tcp://192.0.2.1:7890"}, Destination: "10.89.73.2:80"}
	if !g.Valid() {
		t.Fatal("invalid fixture")
	}
	if _, ok := s.approved(g.Request(false)); ok {
		t.Fatal("unapproved profile accepted")
	}
	if err := os.Mkdir(filepath.Join(s.base, "private"), 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(g)
	path := filepath.Join(s.base, "private", "mesh-"+g.InstanceID+".json")
	if err != nil || os.WriteFile(path, raw, 0600) != nil {
		t.Fatal("write profile")
	}
	if _, ok := s.approved(g.Request(false)); ok != (os.Getuid() == 0) {
		t.Fatal("ownership check failed")
	}
	if _, ok := parseApproval(raw, g.Request(false)); !ok {
		t.Fatal("matching profile rejected")
	}
	if _, ok := parseApproval(raw, g.Request(true)); ok {
		t.Fatal("unapproved STUN enabled")
	}
	g.Address = "10.89.73.4/24"
	if _, ok := parseApproval(raw, g.Request(false)); ok {
		t.Fatal("address change accepted")
	}
}
