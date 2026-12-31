package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/devices"
	"solomast/internal/httpapi"
	api "solomast/internal/httpapi/generated"
	"solomast/internal/mesh"
	meshpg "solomast/internal/mesh/pgstore"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

type meshPanel struct {
	t       *testing.T
	pool    *pgxpool.Pool
	api     http.Handler
	svc     *mesh.Service
	ws, url string
	cookies []*http.Cookie
}

func newMeshPanel(t *testing.T) *meshPanel {
	t.Helper()
	p := &meshPanel{t: t, pool: pgdb.OpenTestPool(t)}
	store := accesspg.New(p.pool)
	cipher, err := crypto.DeriveEnvelopeCipher("network-test-master-key")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := access.New(store, access.Config{Cipher: cipher})
	if err != nil {
		t.Fatal(err)
	}
	p.svc = &mesh.Service{Store: &meshpg.Store{Pool: p.pool, Audit: store.InsertAuditLogTx}, CLI: filepath.Join(t.TempDir(), "missing")}
	p.api = httpapi.NewServer(httpapi.Deps{Access: auth, Devices: &devices.Service{}, Mesh: p.svc})
	rec := doJSON(t, p.api, "POST", "/api/v1/auth/bootstrap", map[string]string{"username": "meshowner", "password": "mesh-passphrase-2026"}, nil)
	var b api.BootstrapResponse
	decodeJSON(t, rec.Body.Bytes(), &b)
	p.ws = b.DefaultWorkspace.Id
	p.cookies = []*http.Cookie{findCookie(rec.Result().Cookies(), httpapi.SessionCookieName)}
	p.url = "https://panel.test/api/v1/workspaces/" + p.ws + "/virtual-networks"
	p.svc.Issuers = []mesh.Issuer{{Workspace: id.WorkspaceID(p.ws), Network: "lab-main", CIDR: "10.89.21.0/24", Instance: uuid.NewString(), Peer: "tcp://127.0.0.1:12000", RPCPort: 12345, Destination: "10.89.21.2:8080"}}
	return p
}

func (p *meshPanel) change(c api.NetworkChange, want int) string {
	p.t.Helper()
	r := doJSON(p.t, p.api, "POST", p.url, c, p.cookies)
	if r.Code != want || r.Header().Get("Cache-Control") != "no-store" {
		p.t.Fatalf("%s got %d, want %d: %.200s", c.Action, r.Code, want, r.Body.String())
	}
	if want != 200 {
		return ""
	}
	var v api.NetworkResult
	decodeJSON(p.t, r.Body.Bytes(), &v)
	if v.Id == "" {
		p.t.Fatal("missing id")
	}
	return v.Id
}

func (p *meshPanel) read() api.VirtualNetworkList {
	p.t.Helper()
	r := doJSON(p.t, p.api, "GET", p.url, nil, p.cookies)
	inventory := r.Body.String()
	// Only advertised addresses are owner-visible. Relay fixture endpoints also use loopback.
	for _, i := range p.svc.Issuers {
		for _, r := range i.Relays {
			inventory = strings.ReplaceAll(inventory, `"peer":"`+r.Peer+`"`, "")
		}
	}
	for _, private := range []string{"credential", "proof", "rpcPort", "instanceId", "requestCode", "127.0.0.1", "upstream", `"listen"`} {
		if strings.Contains(inventory, private) {
			p.t.Fatal("private field in inventory", private)
		}
	}
	var v api.VirtualNetworkList
	decodeJSON(p.t, r.Body.Bytes(), &v)
	return v
}

func (p *meshPanel) enroll(member, token, action string, want int) api.NetworkDelivery {
	p.t.Helper()
	req := httptest.NewRequestWithContext(p.t.Context(), "POST", p.url+"/enrollment", strings.NewReader(`{"memberId":"`+member+`","action":"`+action+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.AddCookie(p.cookies[0])
	rec := httptest.NewRecorder()
	p.api.ServeHTTP(rec, req)
	if rec.Code != want || rec.Header().Get("Cache-Control") != "no-store" {
		p.t.Fatalf("%s returned %d, want %d", action, rec.Code, want)
	}
	var v api.NetworkDelivery
	if want == 200 && json.Unmarshal(rec.Body.Bytes(), &v) != nil {
		p.t.Fatal("invalid delivery")
	}
	if action != "claim" && v.Credential != "" {
		p.t.Fatal("unexpected key")
	}
	return v
}

func TestNetworkAdministration(t *testing.T) {
	p := newMeshPanel(t)
	if doJSON(t, p.api, "GET", p.url, nil, nil).Code != 401 || doJSON(t, p.api, "GET", strings.Replace(p.url, p.ws, id.NewWorkspace().String(), 1), nil, p.cookies).Code != 403 || doJSON(t, p.api, "GET", strings.Replace(p.url, "https:", "http:", 1), nil, p.cookies).Code != 403 {
		t.Fatal("owner, workspace or transport guard bypassed")
	}
	c := api.NetworkChange{Action: "create", Name: "Home", Cidr: "10.89.21.0/24"}
	for _, bad := range []string{"10.0.0.0/8", "127.0.0.0/24", "192.0.2.0/24", "10.1.2.3/24"} {
		p.change(api.NetworkChange{Action: "create", Name: "Invalid", Cidr: bad}, 400)
	}
	n := p.change(c, 200)
	p.change(c, 409)
	n2 := p.change(api.NetworkChange{Action: "create", Name: "Work", Cidr: "10.89.22.0/24"}, 200)
	token, _ := crypto.RandomToken(32)
	invite := api.NetworkChange{Action: "invite", Name: "Laptop", NetworkId: n2, RequestCode: crypto.HashToken(token), Hours: 2}
	p.change(invite, 409)
	invite.NetworkId = n
	member := p.change(invite, 200)
	p.change(invite, 409)
	p.enroll(member, "", "inspect", 403)
	p.enroll(member, invite.RequestCode, "claim", 403)
	p.svc.Issuers[0].STUNServers = []string{"192.0.2.1:3478", "192.0.2.2:3478"}
	d := p.enroll(member, token, "inspect", 200)
	if strings.Join(d.StunServers, ",") != "192.0.2.1:3478,192.0.2.2:3478" {
		t.Fatal("missing reviewed STUN servers")
	}
	if d.Address != "10.89.21.3/24" || d.State != "pending" {
		t.Fatalf("invalid reservation %q %s", d.Address, d.State)
	}
	p.enroll(member, token, "confirm", 409)
	p.change(api.NetworkChange{Action: "remove", NetworkId: n}, 409)
	v := p.read()
	if len(v.Networks) != 2 || !v.Networks[0].Configured || v.Networks[1].Configured || len(v.Members) != 1 {
		t.Fatal("incorrect network list")
	}
	p.svc.Issuers[0].Destination = "10.89.21.2:1111"
	p.enroll(member, token, "inspect", 409)
	p.svc.Issuers[0].Destination = d.Destination
	p.change(api.NetworkChange{Action: "revoke", MemberId: member}, 200)
	p.enroll(member, token, "claim", 403)
	token, _ = crypto.RandomToken(32)
	invite.RequestCode = crypto.HashToken(token)
	stale := p.change(invite, 200)
	if _, err := p.pool.Exec(t.Context(), `UPDATE mesh.members SET invite_until=now()-interval '1 second' WHERE workspace_id=$1 AND id=$2`, p.ws, stale); err != nil {
		t.Fatal(err)
	}
	p.enroll(stale, token, "claim", 403)
	p.change(api.NetworkChange{Action: "remove", NetworkId: n}, 200)
	if len(p.read().Networks) != 1 {
		t.Fatal("removal affected another network")
	}
	var count int
	if err := p.pool.QueryRow(t.Context(), `SELECT count(*) FROM access.audit_logs WHERE workspace_id=$1 AND target_type='mesh'`, p.ws).Scan(&count); err != nil || count != 6 {
		t.Fatal(count, err)
	}
}

func TestNetworkConcurrentReservations(t *testing.T) {
	p := newMeshPanel(t)
	n := p.change(api.NetworkChange{Action: "create", Name: "Home", Cidr: "10.89.21.0/24"}, 200)
	var actor mesh.Actor
	actor.Workspace = id.WorkspaceID(p.ws)
	if err := p.pool.QueryRow(t.Context(), `SELECT user_id FROM access.workspace_members WHERE workspace_id=$1 AND role='owner'`, p.ws).Scan(&actor.User); err != nil {
		t.Fatal(err)
	}
	const count = 8
	done := make(chan error, count)
	for range count {
		go func() {
			token, err := crypto.RandomToken(32)
			if err == nil {
				_, err = p.svc.Change(t.Context(), actor, mesh.Change{Action: "invite", Name: "Device", NetworkID: n, RequestCode: crypto.HashToken(token), Hours: 1})
			}
			done <- err
		}()
	}
	for range count {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	seen := map[string]bool{}
	for _, m := range p.read().Members {
		if seen[m.Address] || m.Address == "10.89.21.2/24" {
			t.Error("overlapping reservation")
		}
		seen[m.Address] = true
	}
	if len(seen) != count {
		t.Fatal("lost reservations")
	}
}
