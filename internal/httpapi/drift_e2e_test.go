package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/configs"
	configpg "solomast/internal/configs/pgstore"
	"solomast/internal/devices"
	"solomast/internal/httpapi"
	api "solomast/internal/httpapi/generated"
	"solomast/internal/platform/crypto"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/driftprobe"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/topology"
	topologypg "solomast/internal/topology/pgstore"
)

type driftDevice struct {
	online, fail  bool
	scans, writes int
	report        driftprobe.Report
}

func (d *driftDevice) Online(string, string) bool { return d.online }
func (d *driftDevice) Operate(_ context.Context, _ devices.Key, f proto.Frame) (proto.Frame, error) {
	if !d.online || !f.RootAccess || f.Action != "drift" {
		return proto.Frame{}, errors.New("not authorized")
	}
	if f.Destination == "scan" {
		d.scans++
		raw, e := json.Marshal(d.report)
		return proto.Frame{Data: raw}, e
	}
	var before driftprobe.Reading
	if f.Destination != "restore" || json.Unmarshal(f.Data, &before) != nil || before != d.report.Items[0] {
		return proto.Frame{}, errors.New("stale")
	}
	d.writes++
	if d.fail {
		return proto.Frame{}, errors.New("refused")
	}
	d.report.Items[0].Actual = f.Content
	return proto.Frame{Content: f.Content}, nil
}

func TestConfigurationDrift(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()
	store := accesspg.New(pool)
	cipher, err := crypto.DeriveEnvelopeCipher("configuration-drift-test-master")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := access.New(store, access.Config{Cipher: cipher})
	if err != nil {
		t.Fatal(err)
	}
	site, app := id.NewHosting(), id.NewAppInstance()
	f := &driftDevice{online: true, report: driftprobe.Report{Items: []driftprobe.Reading{
		{Kind: "docker", Key: strings.Repeat("a", 64), Name: "cache", Actual: "always"},
		{Kind: "nginx", Key: "conf.d/dev.conf", Name: "conf.d/dev.conf", Actual: driftprobe.Digest([]byte("secret"))},
		{Kind: "site", Key: site, Owner: site, Name: site, Actual: driftprobe.Digest([]byte("edited"))},
		{Kind: "docker", Key: strings.Repeat("b", 64), Name: "app-db", Owner: app, Service: "db", Actual: "no"},
	}}}
	db := &configpg.Store{Pool: pool, Audit: store.InsertAuditLogTx}
	svc := configs.NewDriftService(db, f)
	graph := &topology.Service{Store: &topologypg.Store{Pool: pool}, Online: f.Online}
	srv := httpapi.NewServer(httpapi.Deps{Access: auth, Devices: &devices.Service{}, Drift: svc, Topology: graph})
	type m = map[string]any
	rec := doJSON(t, srv, "POST", "/api/v1/auth/bootstrap", m{"username": "driftadmin", "password": "test-drift-password-2026"}, nil)
	var b api.BootstrapResponse
	decodeJSON(t, rec.Body.Bytes(), &b)
	cookies := []*http.Cookie{findCookie(rec.Result().Cookies(), httpapi.SessionCookieName)}
	ws, dev := b.DefaultWorkspace.Id, id.NewDevice().String()
	url := "https://example.com/api/v1/workspaces/" + ws + "/drift"
	exec := func(query string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, query, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(`INSERT INTO devices.hosts(workspace_id,id,local_host,public_key,snapshot)
 VALUES($1,$2,false,'key','{"apps":true,"host":"edge","note":"secret"}')`, ws, dev)
	exec(`INSERT INTO ingress.resources(workspace_id,id,kind,device_id,name,revision,applied,state,applied_digest)
 VALUES($1,$2,'site',$3,'Website',1,1,'running',$4)`, ws, site, dev, driftprobe.Digest([]byte("published")))
	project := id.NewProject().String()
	exec(`INSERT INTO projects.projects(id,workspace_id,name,slug,created_by) VALUES($1,$2,'Portal','portal',$3)`, project, ws, b.User.Id)
	exec(`INSERT INTO ingress.versions VALUES($1,$2,1,jsonb_build_object('environment','prod','projectId',$3::text),'secret','admin',now())`, ws, site, project)
	exec(`INSERT INTO appstore.instances(workspace_id,id,device_id,name,source_id,source_name,app,state,generation,revision,placement_confirmed_at)
 VALUES($1,$2,$3,'Redis','catalog','catalog','redis','running',2,1,now())`, ws, app, dev)
	exec(`INSERT INTO appstore.revisions(workspace_id,instance_id,revision,author,release,compose,params,secrets)
 VALUES($1,$2,1,'admin','{}','services: {db: {image: redis:7, restart: always}}','{}','secret')`, ws, app)
	request := func(body m, status int) api.DriftHost {
		t.Helper()
		verb := "GET"
		if body != nil {
			verb = "POST"
			body["deviceId"] = dev
		}
		r := doJSON(t, srv, verb, url, body, cookies)
		if r.Code != status || r.Header().Get("Cache-Control") != "no-store" || strings.Contains(r.Body.String(), "secret") {
			t.Fatalf("status %d for %v: %.280s", r.Code, body, r.Body.String())
		}
		if status != 200 {
			return api.DriftHost{}
		}
		var v api.DriftSnapshot
		decodeJSON(t, r.Body.Bytes(), &v)
		if len(v.Hosts) != 1 {
			t.Fatal(v)
		}
		return v.Hosts[0]
	}
	if doJSON(t, srv, "GET", url, nil, nil).Code != 401 || doJSON(t, srv, "GET", strings.Replace(url, "https:", "http:", 1), nil, cookies).Code != 403 {
		t.Fatal("insecure")
	}
	if h := request(nil, 200); h.Enabled || len(h.Items) > 0 || f.scans != 0 {
		t.Fatal("passive read scanned device")
	}
	schedule := func() {
		t.Helper()
		// A fresh service also verifies that the policy and retry budget survive a restart.
		e := configs.NewDriftService(db, f).Change(ctx, configs.Actor{Workspace: id.WorkspaceID(ws)}, configs.DriftChange{Action: "scheduled", DeviceID: dev})
		if e != nil {
			t.Fatal(e)
		}
	}
	schedule()
	if f.scans != 0 {
		t.Fatal("scan without consent")
	}
	h := request(m{"action": "enable"}, 200)
	if !h.Enabled || len(h.Items) != 4 || h.Items[0].State != "candidate" || h.Items[2].State != "changed" || h.Items[2].Focus != site ||
		h.Items[3].Expected != "always" || h.Items[3].Focus != app || f.writes != 0 {
		t.Fatalf("inventory %+v", h)
	}
	if h.Items[2].Project != "Portal" {
		t.Fatal("missing project")
	}
	exec(`INSERT INTO access.project_permission_overrides(id,workspace_id,project_id,user_id,permission,effect,granted_by)
 VALUES($1,$2,$3,$4,'project.read','deny',$4)`, id.NewOperation().String(), ws, project, b.User.Id)
	if request(nil, 200).Items[2].Project != "" {
		t.Fatal("project name survived revocation")
	}
	action := func(i api.DriftItem, verb string) m { return m{"id": i.Id, "revision": i.Revision, "action": verb} }
	exec(`UPDATE appstore.instances SET locked=true WHERE workspace_id=$1 AND id=$2`, ws, app)
	request(action(h.Items[3], "restore"), 409)
	if request(nil, 200).Items[3].State != "protected" || f.writes != 0 {
		t.Fatal("locked application")
	}
	h = request(action(h.Items[1], "ignore"), 200)
	checkGraph := func(want int) {
		t.Helper()
		r := doJSON(t, srv, "GET", strings.TrimSuffix(url, "drift")+"topology?focus="+dev, nil, cookies)
		if r.Code != 200 || strings.Contains(r.Body.String(), "secret") {
			t.Fatalf("topology %d: %.240s", r.Code, r.Body.String())
		}
		var g api.TopologySnapshot
		decodeJSON(t, r.Body.Bytes(), &g)
		count := 0
		for _, e := range g.Edges {
			if e.Source != "drift" {
				continue
			}
			if e.ProviderId != dev || e.Relation != "configuredOn" || (e.ConsumerId != h.Items[0].Id && e.ConsumerId != h.Items[1].Id) {
				t.Fatal("wrong device binding", e)
			}
			count++
		}
		if count != want {
			t.Fatalf("expected %d enrolled bindings, got %+v", want, g.Edges)
		}
	}
	checkGraph(0)
	if h.Items[1].State != "ignored" {
		t.Fatal("ignore")
	}
	f.report.Items[1].Ports = "8080"
	f.report.Items[1].Actual = driftprobe.Digest([]byte("listen 8080;"))
	h = request(action(h.Items[0], "enroll"), 200)
	checkGraph(1)
	if h.Items[0].Focus != h.Items[0].Id || h.Items[0].Expected != "always" || h.Items[1].State != "candidate" {
		t.Fatal("baseline or ignore scope")
	}
	request(action(h.Items[2], "restore"), 409)
	h = request(action(h.Items[1], "enroll"), 200)
	checkGraph(2)
	f.report.Items[1].Ports = "9090"
	f.report.Items[1].Actual = driftprobe.Digest([]byte("listen 9090;"))
	h = request(m{"action": "scan"}, 200)
	if i := h.Items[1]; i.ActualPorts != "9090" || i.ExpectedPorts != "8080" || i.Writable || i.State != "changed" {
		t.Fatal(i)
	}
	f.report.Items[0].Actual = "no"
	schedule()
	h = request(nil, 200)
	if h.Items[0].State != "changed" || f.writes != 0 {
		t.Fatal("unexpected automatic recovery")
	}
	h = request(action(h.Items[0], "defer"), 200)
	if h.Items[0].State != "deferred" {
		t.Fatal(h.Items[0])
	}
	f.report.Items[0].Actual = "on-failure:3"
	request(action(h.Items[0], "restore"), 409)
	if f.writes != 0 {
		t.Fatal("stale restore")
	}
	h = request(nil, 200)
	h = request(action(h.Items[0], "adopt"), 200)
	if h.Items[0].State != "matched" || h.Items[0].Version != 2 || f.writes != 0 {
		t.Fatal(h.Items[0])
	}
	f.report.Items[0].Actual = "no"
	h = request(m{"action": "scan"}, 200)
	h = request(action(h.Items[0], "restore"), 200)
	if f.writes != 1 || h.Items[0].State != "matched" || f.report.Items[0].Actual != "on-failure:3" {
		t.Fatal("restore not verified")
	}
	p := action(h.Items[0], "policy")
	p["policy"] = "auto"
	p["endHour"] = 24
	h = request(p, 200)
	if h.Items[0].Policy != "auto" {
		t.Fatal("policy")
	}
	f.report.Items[0].Actual = "no"
	schedule()
	if f.writes != 2 || f.report.Items[0].Actual != "on-failure:3" {
		t.Fatal("automatic repair")
	}
	f.report.Items[0].Actual = "always"
	f.fail = true
	for range 5 {
		schedule()
	}
	h = request(nil, 200)
	if f.writes != 5 || h.Items[0].Failures != 3 || h.Items[0].State != "failed" || h.Items[0].Policy != "assist" {
		t.Fatal(h.Items[0])
	}
	f.online = false
	if request(nil, 200).Items[0].State != "unknown" {
		t.Fatal("offline")
	}
	request(action(h.Items[0], "adopt"), 409)
	f.online = true
	f.report.Items = nil
	if request(m{"action": "scan"}, 200).Items[0].State != "unknown" {
		t.Fatal("lost missing record")
	}
	request(m{"action": "disable"}, 200)
	n := f.scans
	schedule()
	if f.scans != n {
		t.Fatal("paused scan")
	}
	request(m{"action": "enable"}, 200)
	n = f.scans
	exec(`UPDATE access.users SET is_active=false WHERE id=$1`, b.User.Id)
	schedule()
	if f.scans != n {
		t.Fatal("scanned after revocation")
	}
}
