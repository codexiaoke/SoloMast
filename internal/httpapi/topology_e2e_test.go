package httpapi_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/appstore"
	apppg "solomast/internal/appstore/pgstore"
	"solomast/internal/devices"
	"solomast/internal/httpapi"
	api "solomast/internal/httpapi/generated"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/topology"
	topologypg "solomast/internal/topology/pgstore"
)

func TestTopology(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()
	store := accesspg.New(pool)
	cipher, err := crypto.DeriveEnvelopeCipher("topology-test-master-key")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := access.New(store, access.Config{Cipher: cipher})
	if err != nil {
		t.Fatal(err)
	}
	fleet := &devices.Service{}
	svc := &topology.Service{Store: &topologypg.Store{Pool: pool, Audit: store.InsertAuditLogTx}, Online: fleet.Online}
	srv := httpapi.NewServer(httpapi.Deps{Access: auth, Devices: fleet, Topology: svc})
	type m = map[string]any
	rec := doJSON(t, srv, "POST", "/api/v1/auth/bootstrap", m{"username": "topologyadmin", "password": "topology-passphrase-2026"}, nil)
	var b api.BootstrapResponse
	decodeJSON(t, rec.Body.Bytes(), &b)
	cookies := []*http.Cookie{findCookie(rec.Result().Cookies(), httpapi.SessionCookieName)}
	ws := b.DefaultWorkspace.Id
	url := "https://example.com/api/v1/workspaces/" + ws + "/topology"
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	read := func(focus string) api.TopologySnapshot {
		t.Helper()
		r := doJSON(t, srv, "GET", url+"?focus="+focus, nil, cookies)
		if r.Code != 200 || r.Header().Get("Cache-Control") != "no-store" || strings.Contains(r.Body.String(), "HIDDEN") {
			t.Fatalf("snapshot %d %.450s", r.Code, r.Body.String())
		}
		var g api.TopologySnapshot
		decodeJSON(t, r.Body.Bytes(), &g)
		if g.Nodes == nil || g.Edges == nil || g.Dependents == nil || g.Dependencies == nil {
			t.Fatal("missing arrays")
		}
		return g
	}
	change := func(body m, status int) string {
		t.Helper()
		r := doJSON(t, srv, "POST", url, body, cookies)
		if r.Code != status {
			t.Fatalf("change %v: %d %.180s", body, r.Code, r.Body.String())
		}
		var v api.TopologyResult
		if status == 200 {
			decodeJSON(t, r.Body.Bytes(), &v)
			if v.Id == "" {
				t.Fatal("no annotation id")
			}
		}
		return v.Id
	}
	if doJSON(t, srv, "GET", url, nil, nil).Code != 401 || doJSON(t, srv, "GET", strings.Replace(url, "https:", "http:", 1), nil, cookies).Code != 403 {
		t.Fatal("accepted insecure or unauthenticated read")
	}
	if g := read(""); len(g.Nodes) != 0 || g.Incomplete {
		t.Fatal(g)
	}
	dev, app := id.NewDevice().String(), id.NewAppInstance()
	project, site, gateway, cert := id.NewProject().String(), id.NewHosting(), id.NewHosting(), id.NewHosting()
	other := id.NewWorkspace().String()
	foreign := id.NewDevice().String()
	exec(`INSERT INTO access.workspaces(id,slug,name,kind) VALUES($1,'other-topology','HIDDEN','team')`, other)
	exec(`INSERT INTO devices.hosts(workspace_id,id,local_host,public_key,snapshot,last_seen)
 VALUES ($1,$2,false,'a','{"host":"edge","note":"HIDDEN"}',now()), ($3,$4,false,'b','{"host":"HIDDEN"}',now())`, ws, dev, other, foreign)
	exec(`INSERT INTO projects.projects(id,workspace_id,name,slug,created_by) VALUES($1,$2,'Blog','blog',$3)`, project, ws, b.User.Id)
	apps := &apppg.Store{Pool: pool, Audit: store.InsertAuditLogTx}
	operator := appstore.Actor{Workspace: id.WorkspaceID(ws), User: id.UserID(b.User.Id), Name: "admin"}
	instance := appstore.Instance{ID: app, Name: "api", DeviceID: dev, SourceID: "source", SourceName: "HIDDEN", App: "app", Current: appstore.Revision{Params: map[string]string{}}}
	reserve := func(action string) {
		t.Helper()
		if err := apps.Reserve(ctx, operator, action, instance); err != nil {
			t.Fatal(err)
		}
	}
	finish := func(state string) {
		t.Helper()
		instance.State = state
		if err := apps.Finish(ctx, operator, instance, false); err != nil {
			t.Fatal(err)
		}
		instance.Generation += 2
	}
	reserve("deploy")
	if snap := read(dev); len(snap.Dependents) != 0 || !snap.Incomplete {
		t.Fatal("unconfirmed installation", snap)
	}
	finish("running")
	reserve("inspect")
	if snap := read(dev); !slices.Contains(snap.Dependents, app) || !snap.Incomplete {
		t.Fatal("in-flight check lost placement", snap)
	}
	finish("unknown")
	if snap := read(dev); !slices.Contains(snap.Dependents, app) || !snap.Incomplete {
		t.Fatal("lost placement after timeout", snap)
	}
	reserve("inspect")
	finish("missing")
	if snap := read(dev); slices.Contains(snap.Dependents, app) {
		t.Fatal("missing application retained placement", snap)
	}
	reserve("inspect")
	finish("running")
	exec(`INSERT INTO ingress.resources(workspace_id,id,kind,device_id,name,state,revision,applied)
 VALUES ($1,$2,'site',$3,'HIDDEN draft','failed',2,1),($1,$4,'gateway',$3,'edge gateway','running',1,1),($1,$5,'certificate','','TLS','saved',1,0)`, ws, site, dev, gateway, cert)
	exec(`INSERT INTO ingress.versions(workspace_id,id,revision,spec,encrypted_key,author)
 VALUES ($1,$2,1,$3,'HIDDEN','owner'), ($1,$2,2,$4,'HIDDEN','owner'), ($1,$5,1,$6,'HIDDEN','owner')`,
		ws, site, m{"name": "Live", "deviceId": dev, "projectId": project, "type": "app", "appId": app, "environment": "prod", "content": "HIDDEN", "tls": "certificate", "certificateId": cert}, m{"name": "HIDDEN draft", "type": "proxy", "target": "HIDDEN"}, gateway, m{"name": "gateway", "deviceId": dev})
	g := read(dev)
	want := []string{site, project, app, gateway}
	slices.Sort(want)
	if diff := cmp.Diff(want, g.Dependents); diff != "" || g.Incomplete || len(g.Nodes) != 6 {
		t.Fatalf("reverse %s %+v", diff, g)
	}
	for _, n := range g.Nodes {
		if n.Id == site && (!n.Pending || n.Label != "Live" || n.Environment != "prod") || n.Id == dev && n.State != "offline" {
			t.Fatal(n)
		}
	}
	if !slices.Contains(read(project).Dependencies, cert) {
		t.Fatal("missing indirect certificate dependency")
	}
	for _, e := range g.Edges {
		if e.VerifiedAt == "" || e.Source == "" || e.ManualId != "" {
			t.Fatal(e)
		}
	}
	if doJSON(t, srv, "GET", strings.Replace(url, ws, other, 1), nil, cookies).Code != 403 {
		t.Fatal("read another workspace")
	}
	link := func(consumer, provider, relation string) m {
		return m{"action": "link", "consumerId": consumer, "providerId": provider, "relation": relation}
	}
	change(link(project, foreign, "requires"), 409)
	change(link(dev, dev, "requires"), 400)
	change(m{"action": "forget", "id": site}, 409)
	db := change(m{"action": "register", "kind": "database", "label": "Shared DB"}, 200)
	one := change(link(app, db, "requires"), 200)
	change(link(app, db, "requires"), 409)
	two := change(link(db, app, "requires"), 200)
	three := change(link(dev, db, "related"), 200)
	four := change(link(cert, db, "optional"), 200)
	g = read(db)
	want = []string{app, site, project}
	slices.Sort(want)
	if diff := cmp.Diff(want, g.Dependents); diff != "" || slices.Contains(g.Dependencies, db) {
		t.Fatalf("cycle or optional edges %s %+v", diff, g)
	}
	change(m{"action": "forget", "id": db}, 409)
	for _, key := range []string{one, two, three, four} {
		change(m{"action": "unlink", "id": key}, 200)
	}
	change(m{"action": "unlink", "id": one}, 409)
	change(m{"action": "forget", "id": db}, 200)
	if g = read(dev); len(g.Nodes) != 6 || len(g.Dependents) != 4 {
		t.Fatal("annotations affected source records", g)
	}
	var events int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM access.audit_logs WHERE workspace_id=$1 AND target_type='topology'`, ws).Scan(&events); err != nil || events != 10 {
		t.Fatalf("audit %d %v", events, err)
	}
	domain, template, landing, unrelated := id.NewHosting(), id.NewHosting(), id.NewHosting(), id.NewHosting()
	exec(`INSERT INTO ingress.resources(workspace_id,id,kind,device_id,name,state,revision,applied)
 VALUES ($1,$2,'domain','','example.org','saved',1,0),($1,$3,'template','','Landing','saved',1,0),
 ($1,$4,'site',$5,'Landing','running',1,1),($1,$6,'domain','','ample.org','saved',1,0)`, ws, domain, template, landing, dev, unrelated)
	exec(`INSERT INTO ingress.versions(workspace_id,id,revision,spec,encrypted_key,author)
 VALUES ($1,$2,1,$3,'','owner')`, ws, landing, m{"name": "Landing", "type": "static", "deviceId": dev, "hosts": []string{"example.org", "www.example.org"}, "templateId": template})
	g = read(domain)
	var domainEdges, templateEdges int
	for _, e := range g.Edges {
		if e.ConsumerId != landing {
			continue
		}
		switch e.Relation {
		case "usesDomain":
			domainEdges++
		case "usesTemplate":
			templateEdges++
		}
	}
	if domainEdges != 1 || templateEdges != 1 || !slices.Equal(g.Dependents, []string{landing}) || len(read(template).Dependents) != 0 || len(read(unrelated).Dependents) != 0 {
		t.Fatal("domain matching or template provenance", g)
	}
	exec(`UPDATE ingress.resources SET state='removed' WHERE workspace_id=$1 AND id IN ($2,$3,$4,$5)`, ws, domain, template, landing, unrelated)
	exec(`INSERT INTO access.project_permission_overrides(id,workspace_id,project_id,user_id,permission,effect,granted_by)
 VALUES($1,$2,$3,$4,'project.read','deny',$4)`, id.NewOperation().String(), ws, project, b.User.Id)
	if g = read(dev); slices.Contains(g.Dependents, project) || !g.Incomplete || len(g.Nodes) != 5 {
		t.Fatal("hidden project", g)
	}
	change(link(dev, project, "related"), 409)
	stale := change(m{"action": "register", "kind": "storage", "label": "Disk"}, 200)
	change(link(stale, dev, "requires"), 200)
	exec(`UPDATE devices.hosts SET revoked_at=now() WHERE workspace_id=$1 AND id=$2`, ws, dev)
	change(m{"action": "forget", "id": stale}, 200)
	if g = read(dev); len(g.Dependents) != 0 || len(g.Nodes) != 4 || !g.Incomplete {
		t.Fatal("revoked device", g)
	}
}
