package httpapi_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/devices"
	devicespg "solomast/internal/devices/pgstore"
	"solomast/internal/hostagent"
	"solomast/internal/httpapi"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/crypto"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

func testIssuer(t *testing.T) (string, string) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"device.solomast.internal"}, IsCA: true, BasicConstraintsValid: true, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour)}
	cert, err := x509.CreateCertificate(rand.Reader, template, template, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, kind string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: data}), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	return write("root", "CERTIFICATE", cert), write("key", "PRIVATE KEY", raw)
}

func TestDeviceLifecycle(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	store := accesspg.New(pool)
	cipher, err := crypto.DeriveEnvelopeCipher("httpapi-test-master-key-solomast-2026")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := access.New(store, access.Config{Cipher: cipher})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	svc := &devices.Service{Store: devicespg.New(pool), Address: listener.Addr().String()}
	cert, key := testIssuer(t)
	gateway, err := httpapi.DeviceGateway(t.Context(), svc, store, svc.Address, cert, key, "")
	if err != nil {
		t.Fatal(err)
	}
	stopped := make(chan error, 1)
	go func() { stopped <- gateway.ServeTLS(listener, "", "") }()
	defer func() {
		_ = gateway.Close()
		if err := <-stopped; !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("gateway shutdown: %v", err)
		}
	}()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httpapi.NewServer(httpapi.Deps{Access: auth, Devices: svc, Logger: logger})
	boot := doJSON(t, srv, "POST", "/api/v1/auth/bootstrap", map[string]string{"username": "testAdmin", "password": "testing-security-123!"}, nil)
	var owner generated.BootstrapResponse
	decodeJSON(t, boot.Body.Bytes(), &owner)
	cookies := []*http.Cookie{findCookie(boot.Result().Cookies(), httpapi.SessionCookieName)}
	base := "/api/v1/workspaces/" + owner.DefaultWorkspace.Id + "/devices"
	if r := doJSON(t, srv, "GET", base, nil, nil); r.Code != 401 {
		t.Fatal(r.Code)
	}
	if r := doJSON(t, srv, "GET", "/api/v1/workspaces/"+id.NewWorkspace().String()+"/devices", nil, cookies); r.Code != 403 {
		t.Fatal(r.Code)
	}
	if r := doJSON(t, srv, "POST", base+"/invitations", nil, cookies); r.Code != 403 {
		t.Fatal("public HTTP invitation", r.Code)
	}
	resp := doJSON(t, srv, "POST", "https://panel.test"+base+"/invitations", nil, cookies)
	if resp.Code != 200 {
		t.Fatal(resp.Body.String())
	}
	var invitation generated.DeviceInvitation
	decodeJSON(t, resp.Body.Bytes(), &invitation)
	path := filepath.Join(t.TempDir(), "pair")
	if err = os.WriteFile(path, []byte(invitation.Code), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SOLOMAST_DEVICE_PAIR", path)
	t.Setenv("SOLOMAST_LOCAL_ROOT", "")
	t.Setenv("STATE_DIRECTORY", t.TempDir())
	policies := hostagent.NewPolicyStore(hostagent.PolicySnapshot{})
	daemon := hostagent.NewDaemon(logger, policies)
	start := func() func() {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- daemon.Run(ctx) }()
		return func() {
			cancel()
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
	}
	wait := func(online bool, mode generated.DeviceHostHostingMode, rootAccess bool) string {
		t.Helper()
		for range 80 {
			res := doJSON(t, srv, "GET", base, nil, cookies)
			var list generated.DeviceInventory
			decodeJSON(t, res.Body.Bytes(), &list)
			if len(list.Items) == 1 && list.Items[0].LastSeen != "" && list.Items[0].Online == online && list.Items[0].HostingMode == mode && list.Items[0].RootAccess == rootAccess {
				return list.Items[0].Id
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("unexpected connection status")
		return ""
	}
	stop := start()
	device := wait(true, generated.Restricted, false)
	stop()
	wait(false, generated.Restricted, false)
	policies.Swap(hostagent.PolicySnapshot{HostingMode: hostagent.HostingModeFull})
	stop = start()
	if wait(true, generated.Full, false) != device {
		t.Fatal("legacy host gained root or changed identity")
	}
	stop()
	wait(false, generated.Full, false)
	policies.Swap(hostagent.PolicySnapshot{HostingMode: hostagent.HostingModeFull, RootAccess: true, PrivilegeMode: hostagent.PrivilegePersistent})
	stop = start()
	if wait(true, generated.Full, true) != device {
		t.Fatal("identity changed on restart")
	}
	stop()
	wait(false, generated.Full, true)
	data, err := base64.RawURLEncoding.DecodeString(invitation.Code)
	if err != nil {
		t.Fatal(err)
	}
	var inv proto.Invitation
	decodeJSON(t, data, &inv)
	k := devices.Key{Workspace: inv.Workspace, ID: id.NewDevice().String()}
	if svc.Store.Pair(t.Context(), k, []byte("replay"), crypto.HashToken(inv.Token), false) == nil {
		t.Fatal("replayed invitation")
	}
	metrics := base + "/" + device + "/metrics?window=15m"
	if res := doJSON(t, srv, "GET", metrics, nil, nil); res.Code != 401 {
		t.Fatal("guest metrics", res.Code)
	}
	for path, code := range map[string]int{
		base + "/" + device + "/metrics?window=all": 400,
		base + "/bad/metrics?window=1h":             400,
		"/api/v1/workspaces/" + id.NewWorkspace().String() + "/devices/" + device + "/metrics?window=1h": 403,
		base + "/" + id.NewDevice().String() + "/metrics?window=6h":                                      404,
	} {
		if r := doJSON(t, srv, "GET", path, nil, cookies); r.Code != code {
			t.Fatalf("metrics %s: %d %s", path, r.Code, r.Body)
		}
	}
	sample := proto.Snapshot{CPU: 82, Memory: 400, Available: 100, Disk: 800, Free: 400, Rx: 32, Tx: 12, Load: &[3]float64{1.5, 1.2, 0.6}, IO: &[2]int64{2000, 4000}, Samples: []proto.Sample{{CPU: 25, At: 1}}}
	hostKey := devices.Key{Workspace: inv.Workspace, ID: device}
	// The Linux daemon can already have submitted a reading. Keep this fixture independent of its platform.
	if _, err = pool.Exec(t.Context(), `DELETE FROM devices.metrics WHERE workspace_id=$1 AND device_id=$2`, inv.Workspace, device); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = svc.Store.Observe(t.Context(), hostKey, sample); err != nil {
			t.Fatal(err)
		}
	}
	read := func(url string) generated.DeviceMetrics {
		t.Helper()
		res := doJSON(t, srv, "GET", url, nil, cookies)
		if res.Code != 200 {
			t.Fatalf("metrics: %d %s", res.Code, res.Body)
		}
		var data generated.DeviceMetrics
		decodeJSON(t, res.Body.Bytes(), &data)
		return data
	}
	history := read(metrics)
	if len(history.Points) != 1 || history.End-history.Start != 900 || history.StepSeconds != 5 {
		t.Fatalf("unexpected series: %+v", history)
	}
	row := history.Points[0]
	want := generated.DeviceMetricValues{
		Cpu: new(82.0), Memory: new(75.0), Disk: new(50.0), Rx: new(32.0), Tx: new(12.0),
		Load1: new(1.5), Load5: new(1.2), Load15: new(0.6), Read: new(2000.0), Write: new(4000.0),
	}
	if diff := cmp.Diff(want, row.Average, cmpopts.EquateApprox(0, 0.0001)); diff != "" || row.Gap || row.Samples != 1 || row.At < history.Start {
		t.Fatalf("wrong device measurement: %+v %s", row, diff)
	}
	if _, err = pool.Exec(t.Context(), `INSERT INTO devices.metrics(workspace_id,device_id,sampled_at,day_slot,cpu)
		SELECT $1,$2,at,mod(floor(extract(epoch FROM at)/86400),8),value
		FROM (VALUES (date_trunc('hour',now())-interval '5 minutes',10),(date_trunc('hour',now())-interval '4 minutes 55 seconds',100),(now()-interval '8 days',99)) as old(at,value)`, inv.Workspace, device); err != nil {
		t.Fatal(err)
	}
	history = read(base + "/" + device + "/metrics?window=7d")
	if len(history.Points) != 2 || history.StepSeconds != 1800 || !history.Points[1].Gap {
		t.Fatalf("unexpected rollup: %+v", history)
	}
	bucket := history.Points[0]
	if bucket.Samples != 2 || *bucket.Maximum.Cpu != 100 || *bucket.Minimum.Cpu != 10 || *bucket.Average.Cpu != 55 || bucket.Average.Rx != nil {
		t.Fatal("missing peak or filled gap")
	}
	if err = devicespg.New(pool).ExpireMetrics(t.Context()); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = pool.QueryRow(t.Context(), `SELECT count(*) FROM devices.metrics WHERE workspace_id=$1 AND device_id=$2`, inv.Workspace, device).Scan(&count); err != nil || count != 3 {
		t.Fatal("retention", count, err)
	}
	stop = start()
	defer stop()
	wait(true, generated.Full, true)
	route := base + "/" + device + "/actions"
	for _, tc := range []struct {
		origin, action string
		status         int
	}{
		{"", "terminals", 403}, {"", "terminalNew", 403}, {"", "terminalEnd", 403}, {"", "move", 403}, {"", "download", 403}, {"", "upload", 403}, {"", "revoke", 403}, {"", "files", 403}, {"", "save", 403}, {"", "restart", 403},
		{"https://panel.test", "shell", 400}, {"https://panel.test", "revoke", 200},
	} {
		res := doJSON(t, srv, "POST", tc.origin+route, map[string]string{"action": tc.action}, cookies)
		if res.Code != tc.status {
			t.Fatalf("%s %d %s", tc.action, res.Code, res.Body.String())
		}
	}
	if res := doJSON(t, srv, "GET", metrics, nil, cookies); res.Code != 404 {
		t.Fatal("revoked metrics", res.Code)
	}
	if err = svc.Store.Observe(t.Context(), hostKey, sample); err == nil {
		t.Fatal("accepted revoked heartbeat")
	}
	if hosts, err := svc.List(t.Context(), inv.Workspace); err != nil || len(hosts) > 0 {
		t.Fatal("revoked device visible")
	}
	local := devices.Key{Workspace: inv.Workspace, ID: id.NewDevice().String()}
	if err := svc.Store.Pair(t.Context(), local, []byte("first"), "original", true); err != nil {
		t.Fatal(err)
	}
	if err := svc.Store.Revoke(t.Context(), local); err != nil {
		t.Fatal(err)
	}
	local.ID = id.NewDevice().String()
	if svc.Store.Pair(t.Context(), local, []byte("second"), "original", true) == nil {
		t.Fatal("reused local secret")
	}
	if err := svc.Store.Pair(t.Context(), local, []byte("second"), "rotated", true); err != nil {
		t.Fatal(err)
	}
}

func TestHeadlessEdgePairing(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	store := accesspg.New(pool)
	cipher, err := crypto.DeriveEnvelopeCipher("headless-device-integration-test")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := access.New(store, access.Config{Cipher: cipher})
	if err != nil {
		t.Fatal(err)
	}
	svc := &devices.Service{Store: devicespg.New(pool)}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httpapi.NewServer(httpapi.Deps{Access: auth, Devices: svc, Logger: logger})
	var owner generated.BootstrapResponse
	boot := doJSON(t, srv, "POST", "/api/v1/auth/bootstrap", map[string]string{"username": "edgeAdmin", "password": "testing-security-123!"}, nil)
	decodeJSON(t, boot.Body.Bytes(), &owner)
	ws := owner.DefaultWorkspace.Id
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	svc.Address = ln.Addr().String()
	cert, key := testIssuer(t)
	gateway, err := httpapi.DeviceGateway(t.Context(), svc, store, svc.Address, cert, key, "")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- gateway.ServeTLS(ln, "", "") }()
	defer func() {
		_ = gateway.Close()
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("gateway shutdown: %v", err)
		}
	}()
	code, _, err := svc.Invite(t.Context(), ws)
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(t.TempDir(), "device-state")
	policies := hostagent.NewPolicyStore(hostagent.PolicySnapshot{HostingMode: hostagent.HostingModeRestricted})
	ctl := hostagent.NewLocalControlServer(logger, policies, "", state, "test", hostagent.HostRoleDevChannel)
	ctl.SetInitialPanelURL("https://another.example")
	ctl.EnableEdge()
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- ctl.RunEdge(ctx) }()
	defer func() {
		cancel()
		if err := <-stopped; err != nil {
			t.Error(err)
		}
	}()
	handler := ctl.Handler()
	send := func(path string, data map[string]string, want int) {
		t.Helper()
		r := doJSON(t, handler, "POST", "/v1/"+path, data, nil)
		if r.Code != want {
			t.Fatalf("%s status %d want %d", path, r.Code, want)
		}
	}
	invite := map[string]string{"code": code}
	send("pair", invite, 409)
	send("mode", map[string]string{"role": "edge_node"}, 200)
	send("pair", map[string]string{"code": "not-a-code"}, 400)
	send("pair", invite, 400)
	send("mode", map[string]string{"panelUrl": "https://127.0.0.1:18080"}, 200)
	send("pair", invite, 200)
	send("pair", invite, 409)
	info, err := os.Stat(filepath.Join(state, "identity.json"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("missing private identity")
	}
	wait := func(online, paired bool) string {
		t.Helper()
		for range 100 {
			hosts, err := svc.List(ctx, ws)
			if err != nil {
				t.Fatal(err)
			}
			var status hostagent.LocalControlStatus
			decodeJSON(t, doJSON(t, handler, "GET", "/v1/status", nil, nil).Body.Bytes(), &status)
			if len(hosts) == 1 && hosts[0].Seen != nil && hosts[0].Online == online && status.Paired == paired && status.GatewayConnected != nil && *status.GatewayConnected == online {
				return hosts[0].ID
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("expected gateway online=%v paired=%v", online, paired)
		return ""
	}
	device := wait(true, true)
	raw, err := os.ReadFile(filepath.Join(state, "identity.json"))
	if err != nil {
		t.Fatal(err)
	}
	var staged map[string]any
	decodeJSON(t, raw, &staged)
	staged["Address"] = "panel.example.org:18443"
	inspect := func() (string, error) {
		data, err := json.Marshal(staged)
		if err != nil {
			t.Fatal(err)
		}
		return hostagent.IdentitySummary(bytes.NewReader(data))
	}
	summary, err := inspect()
	privateKey, ok := staged["Key"].(string)
	if err != nil || !ok || !strings.Contains(summary, device) || !strings.Contains(summary, "panel.example.org:18443") || strings.Contains(summary, privateKey) {
		t.Fatal("unexpected migration prompt")
	}
	for _, field := range []string{"Root", "Key", "Certificate", "Address"} {
		original := staged[field]
		staged[field] = make([]byte, 64)
		if _, err := inspect(); err == nil {
			t.Fatalf("accepted invalid %s", field)
		}
		staged[field] = original
	}
	var list generated.DeviceInventory
	cookies := []*http.Cookie{findCookie(boot.Result().Cookies(), httpapi.SessionCookieName)}
	res := doJSON(t, srv, "GET", "/api/v1/workspaces/"+ws+"/devices", nil, cookies)
	decodeJSON(t, res.Body.Bytes(), &list)
	root := filepath.Join(filepath.Dir(state), "device-files")
	if len(list.Items) != 1 || list.Items[0].RestrictedRoot == nil || *list.Items[0].RestrictedRoot != root {
		t.Fatal("inventory did not report the headless file grant")
	}
	send("mode", map[string]string{"role": "dev_channel"}, 200)
	wait(false, true)
	send("mode", map[string]string{"role": "edge_node"}, 200)
	if wait(true, true) != device {
		t.Fatal("role change lost identity")
	}
	send("emergency/unbind", nil, 200)
	wait(false, false)
	send("mode", map[string]string{"role": "edge_node"}, 200)
	send("pair", invite, 502)
	wait(false, false)
}
