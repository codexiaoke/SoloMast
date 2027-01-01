package httpapi_test

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	api "solomast/internal/httpapi/generated"
	"solomast/internal/mesh"
)

func TestNetworkRelayQuality(t *testing.T) {
	bin := os.Getenv("SOLOMAST_TEST_MESH_CLIENT_DIR")
	if bin == "" || testing.Short() || os.Getenv("SOLOMAST_TEST_RELAY_QUALITY") != "1" {
		t.Skip("requires the specialized EasyTier client and two local relay processes")
	}
	p := newMeshPanel(t)
	i, secret := p.startIssuerWithSecret(29)
	upstream := i.Peer
	local := func() string { return fmt.Sprintf("127.0.0.1:%d", meshPort(t)) }
	// Keep the direct endpoint offline without stopping either relay.
	i.Peer = "tcp://" + local()
	delays := map[string]*atomic.Int64{}
	for _, id := range []string{"east", "west"} {
		listen, endpoint := local(), local()
		delays[id] = new(atomic.Int64)
		relayLink(t, endpoint, listen, delays[id])
		i.Relays = append(i.Relays, mesh.Relay{ID: id, Peer: "tcp://" + endpoint, Listen: listen, Upstream: upstream})
	}
	p.svc.Issuers = []mesh.Issuer{i}
	n := p.change(api.NetworkChange{Action: "create", Name: "Quality", Cidr: i.CIDR}, 200)
	for _, slot := range i.Relays {
		p.launchRelay(bin, slot, secret)
		p.changeRelay(slot.ID, true, 200)
	}
	for _, slot := range i.Relays {
		p.waitRelay(slot.ID, "listening")
	}
	_, cli := p.startClient(bin)
	code := strings.Fields(cli(true, "mesh", "request"))[2]
	m := p.change(api.NetworkChange{Action: "invite", NetworkId: n, Name: "Laptop", RequestCode: code, Hours: 1}, 200)
	ticket, port := p.ws+"."+m, strconv.Itoa(int(meshPort(t)))
	instance := strings.Fields(cli(true, "mesh", "inspect", ticket, port))[0]
	cli(true, "mesh", "join", ticket, port)
	cli(true, "mesh", "connect", instance, "--observe")
	start := time.Now()
	last := ""
	read := func() string {
		t.Helper()
		status := cli(true, "mesh", "ls")
		if _, path, ok := strings.Cut(status, "path="); ok {
			headline, _, _ := strings.Cut(path, " changed=")
			headline, _, _ = strings.Cut(headline, " next-hop")
			if _, q, ok := strings.Cut(path, " quality="); ok {
				headline, _, _ = strings.Cut(headline, " quality=")
				suffix, _, _ := strings.Cut(q, " changed=")
				headline += " " + suffix
			}
			if headline != last {
				t.Log(time.Since(start).Round(time.Millisecond), headline)
				last = headline
			}
		}
		return status
	}
	var checkStream func()
	wait := func(want, via string, switches int, limit time.Duration) string {
		t.Helper()
		var status string
		for until := time.Now().Add(limit); time.Now().Before(until); {
			status = read()
			ok := string(relayBody(t, "http://127.0.0.1:"+port, time.Second)) == "mesh-29"
			if checkStream != nil {
				if !ok {
					t.Fatal("lost service while both relays were live")
				}
				checkStream()
			}
			if ok && strings.Contains(status, "path=relay hops=2 relay="+via) && strings.Contains(status, "quality="+want) && strings.Contains(status, fmt.Sprintf("switches=%d ", switches)) {
				return status
			}
			time.Sleep(400 * time.Millisecond)
		}
		t.Fatalf("expected %q via %q, last sample: %s", want, via, status)
		return ""
	}
	initial := wait("steady", "", 0, 30*time.Second)
	first, second := "east", "west"
	if strings.Contains(initial, "relay=west") {
		first, second = second, first
	}
	checkStream = persistentRelayEcho(t, "127.0.0.1:"+port)
	checkStream()
	// One brief slowdown must not cause a round trip to the standby relay.
	started := time.Now()
	delays[first].Store(int64(40 * time.Millisecond))
	for time.Since(started) < 2*time.Second {
		checkStream()
		time.Sleep(150 * time.Millisecond)
	}
	delays[first].Store(0)
	time.Sleep(3 * time.Second)
	wait("steady", first, 0, 6*time.Second)
	t.Log("sustained slowdown", time.Since(start).Round(time.Millisecond), first)
	delays[first].Store(int64(40 * time.Millisecond))
	wait("confirming", first, 0, 7*time.Second)
	wait("", second, 1, 12*time.Second)
	delays[first].Store(0)
	delays[second].Store(int64(40 * time.Millisecond))
	wait("cooldown", second, 1, 7*time.Second)
	wait("", first, 2, 30*time.Second)
	// Fault recovery may require a new stream, but must not wait for cooldown.
	checkStream = nil
	p.changeRelay(first, false, 200)
	p.waitRelay(first, "stopped")
	wait("single", second, 2, 18*time.Second)
	cli(true, "mesh", "disconnect", instance)
}

// A single socket prevents transparent HTTP retries from hiding a reconnect.
func persistentRelayEcho(t *testing.T, addr string) func() {
	t.Helper()
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(t.Context(), "tcp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	reader := bufio.NewReader(conn)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr, nil)
	if err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if err := req.Write(conn); err != nil {
			t.Fatal(err)
		}
		res, err := http.ReadResponse(reader, req)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, 64))
		_ = res.Body.Close()
		if err != nil || res.StatusCode != http.StatusOK || string(data) != "mesh-29" {
			t.Fatal("existing stream lost the expected response")
		}
	}
}
