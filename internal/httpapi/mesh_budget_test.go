package httpapi_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	api "solomast/internal/httpapi/generated"
	"solomast/internal/mesh"
	"solomast/internal/mesh/pgstore"
)

func TestNetworkRelayBudget(t *testing.T) {
	core, bin := os.Getenv("SOLOMAST_TEST_METERED_CORE"), os.Getenv("SOLOMAST_TEST_MESH_CLIENT_DIR")
	if core == "" || bin == "" || testing.Short() {
		t.Skip("requires the dedicated Linux relay and stock device binaries")
	}
	p := newMeshPanel(t)
	dir := t.TempDir()
	keys := filepath.Join(dir, "keys")
	if err := os.Mkdir(keys, 0700); err != nil {
		t.Fatal(err)
	}
	p.svc.Issuers = nil
	var ids []string
	for k, name := range []string{"west-home", "west-office"} {
		i, secret := p.startIssuerWithSecret(31 + k)
		listen := fmt.Sprintf("127.0.0.1:%d", meshPort(t))
		i.Relays = []mesh.Relay{{ID: name, Node: "west", Metered: true, Listen: listen, Peer: "tcp://" + listen, Upstream: i.Peer}}
		// Only the relay has a route to the issuer, so every successful request must be accounted for.
		i.Peer = fmt.Sprintf("tcp://127.0.0.1:%d", meshPort(t))
		p.svc.Issuers = append(p.svc.Issuers, i)
		if os.WriteFile(filepath.Join(keys, i.Instance+".key"), []byte(secret), 0600) != nil {
			t.Fatal("write fixture")
		}
		ids = append(ids, p.change(api.NetworkChange{Action: "create", Name: name, Cidr: i.CIDR}, 200))
	}
	i := p.svc.Issuers[0]
	slot := i.Relays[0]
	policy := api.NetworkChange{Action: "setRelayLimits", NetworkId: ids[0], RelayId: slot.ID, Binding: slot.Binding(i), Policy: &api.RelayPolicy{Period: "day", QuotaMiB: 1, Mbps: 12}}
	p.change(policy, 200)
	p.change(policy, 409)
	cfg := filepath.Join(dir, "issuers.json")
	data, err := json.Marshal(p.svc.Issuers)
	if err != nil || os.WriteFile(cfg, data, 0600) != nil {
		t.Fatal("write node fixture")
	}
	launch := func() func() {
		return p.runRelay(bin, dir, cfg, "SOLOMAST_MESH_NODE=west", "SOLOMAST_MESH_RELAY_SECRETS_DIR="+keys, "SOLOMAST_EASYTIER_CORE="+core)
	}
	stop := launch()
	for _, issuer := range p.svc.Issuers {
		p.changeRelay(issuer.Relays[0].ID, true, 200)
	}
	for _, issuer := range p.svc.Issuers {
		p.waitRelay(issuer.Relays[0].ID, "listening")
	}
	for _, n := range p.read().Networks {
		if b := n.Relays[0].Budget; b == nil || !b.Applied || b.UsedBytes != 0 || b.HeldBytes != 0 {
			t.Fatalf("control packets or policy mismatch: %+v", b)
		}
	}
	_, cli := p.startClient(bin)
	var urls []string
	for k, id := range ids {
		code := strings.Fields(cli(true, "mesh", "request"))[2]
		member := p.change(api.NetworkChange{Action: "invite", Name: "Laptop", RequestCode: code, NetworkId: id, Hours: 1}, 200)
		ticket := p.ws + "." + member
		port := strconv.Itoa(int(meshPort(t)))
		instance := strings.Fields(cli(true, "mesh", "inspect", ticket, port))[0]
		cli(true, "mesh", "join", ticket, port)
		cli(true, "mesh", "connect", instance)
		url := "http://127.0.0.1:" + port
		urls = append(urls, url)
		ready := false
		for until := time.Now().Add(16 * time.Second); time.Now().Before(until); {
			body := relayBody(t, url, time.Second)
			if string(body) == fmt.Sprintf("mesh-%d", 31+k) {
				ready = true
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !ready {
			t.Fatal("no relay payload", k)
		}
	}
	var wg sync.WaitGroup
	before := time.Now()
	for _, url := range urls {
		wg.Go(func() { _ = relayBody(t, url+"/bulk", 8*time.Second) })
	}
	for _, issuer := range p.svc.Issuers {
		p.waitRelay(issuer.Relays[0].ID, "exhausted")
	}
	elapsed := time.Since(before)
	wg.Wait()
	var total, slots int64
	for _, n := range p.read().Networks {
		b := n.Relays[0].Budget
		if !b.Applied || !b.Exhausted || b.UsedBytes > 1<<20 || b.UsedBytes < 950000 || b.HeldBytes != 0 || b.SlotBytes <= 0 {
			t.Fatalf("bad consumption %+v", b)
		}
		total = b.UsedBytes
		slots += b.SlotBytes
	}
	if total != slots || elapsed < 500*time.Millisecond {
		t.Fatalf("shared rate or accounting mismatch %d, %d, %s", total, slots, elapsed)
	}
	t.Logf("two networks admitted %d bytes, exhausted in %s", total, elapsed)
	stop()
	last := p.read().Networks[0].Relays[0].Budget.SampledAt
	launch()
	for deadline := time.Now().Add(8 * time.Second); ; {
		b := p.read().Networks[0].Relays[0].Budget
		if b.SampledAt != nil && last != nil && b.SampledAt.After(*last) {
			if !b.Exhausted || b.UsedBytes != total {
				t.Fatal("restart reopened the exhausted node")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no receipt after restart")
		}
		time.Sleep(150 * time.Millisecond)
	}
	policy.Version = 1
	policy.Policy.QuotaMiB = 2
	policy.Policy.Period = "month"
	p.change(policy, 200)
	for _, issuer := range p.svc.Issuers {
		p.waitRelay(issuer.Relays[0].ID, "listening")
	}
	b := p.read().Networks[0].Relays[0].Budget
	if !b.Applied || b.Version != 2 || b.UsedBytes < total || b.Exhausted {
		t.Fatalf("lost allowance after restart: %+v", b)
	}
	for k, url := range urls {
		for until := time.Now().Add(20 * time.Second); ; {
			if string(relayBody(t, url, time.Second)) == fmt.Sprintf("mesh-%d", 31+k) {
				break
			}
			if time.Now().After(until) {
				t.Fatal("route did not resume after quota increase", k)
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
}

func relayBody(t *testing.T, url string, timeout time.Duration) []byte {
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	client := &http.Client{Timeout: timeout, Transport: &http.Transport{DisableKeepAlives: true}}
	res, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	return b
}

func TestNetworkRelayLedger(t *testing.T) {
	p := newMeshPanel(t)
	i := &p.svc.Issuers[0]
	slot := mesh.Relay{Node: "edge", ID: "home", Metered: true, Listen: "127.0.0.1:34011", Peer: "tcp://home.example:34011"}
	i.Relays = []mesh.Relay{slot}
	n := p.change(api.NetworkChange{Action: "create", Name: "Lab", Cidr: i.CIDR}, 200)
	op := api.NetworkChange{Action: "setRelayLimits", NetworkId: n, RelayId: slot.ID, Binding: slot.Binding(*i), Policy: &api.RelayPolicy{Period: "day", QuotaMiB: 1, Mbps: 10}}
	p.change(op, 200)
	p.change(op, 409)
	store := &pgstore.Store{Pool: p.pool}
	ctx := t.Context()
	run := func(fn func(*pgstore.RelaySession)) {
		t.Helper()
		done := errors.New("end of test session")
		once := sync.Once{}
		err := store.Supervise(ctx, i.Workspace, slot.Node, nil, func(s *pgstore.RelaySession) error {
			once.Do(func() { fn(s) })
			return done
		})
		if !errors.Is(err, done) {
			t.Fatal(err)
		}
	}
	run(func(s *pgstore.RelaySession) {
		// Simulate a process crash with an unsettled reservation.
		credit, err := s.Exchange(pgstore.Reservation{}, 128)
		if err != nil || credit.Held != 65536 {
			t.Fatalf("reserve %+v: %v", credit, err)
		}
	})
	run(func(s *pgstore.RelaySession) {
		credit, err := s.Exchange(pgstore.Reservation{}, 1<<20)
		if err != nil || !credit.Exhausted || credit.Held != 0 {
			t.Fatalf("reused frozen credit %+v: %v", credit, err)
		}
	})
	check := p.read().Networks[0].Relays[0].Budget
	if check == nil || check.UsedBytes != 0 || check.HeldBytes != 65536 || !check.Exhausted {
		t.Fatalf("unexpected usage: %+v", check)
	}
	// Move the frozen block and its receipt to the previous period without changing the system clock.
	for _, sql := range []string{
		`UPDATE mesh.relay_days SET day=day-interval '24 hours' WHERE workspace_id=$1 AND node=$2`,
		`UPDATE mesh.relay_limits SET accounted_day=accounted_day-interval '24 hours' WHERE workspace_id=$1 AND node=$2`,
	} {
		if _, err := p.pool.Exec(ctx, sql, i.Workspace, slot.Node); err != nil {
			t.Fatal(err)
		}
	}
	run(func(s *pgstore.RelaySession) {
		credit, err := s.Exchange(pgstore.Reservation{}, 256)
		if err != nil || credit.Exhausted || credit.Held < 256 {
			t.Fatalf("rollover failed: %+v %v", credit, err)
		}
		credit.Used[slot.ID] = 256
		if _, err := s.Exchange(credit, 0); err != nil {
			t.Fatal(err)
		}
	})
	check = p.read().Networks[0].Relays[0].Budget
	if check.UsedBytes != 256 || check.SlotBytes != 256 || check.HeldBytes != 0 || check.Exhausted {
		t.Fatalf("wrong period: %+v", check)
	}
	if _, err := p.pool.Exec(ctx, `UPDATE mesh.relay_limits SET accounted_day=accounted_day+interval '24 hours' WHERE workspace_id=$1 AND node=$2`, i.Workspace, slot.Node); err != nil {
		t.Fatal(err)
	}
	run(func(s *pgstore.RelaySession) {
		if _, err := s.Exchange(pgstore.Reservation{}, 100); err == nil {
			t.Fatal("accepted a clock rollback")
		}
	})
}
