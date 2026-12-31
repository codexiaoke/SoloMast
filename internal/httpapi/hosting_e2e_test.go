package httpapi_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"github.com/jackc/pgx/v5"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/appstore"
	"solomast/internal/devices"
	"solomast/internal/httpapi"
	api "solomast/internal/httpapi/generated"
	"solomast/internal/ingress"
	ingresspg "solomast/internal/ingress/pgstore"
	"solomast/internal/platform/crypto"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/platform/webspec"
)

type webFleet struct {
	secondary, offline string
	renewals           []string
	appFleet
	ports      []proto.Row
	tlsActions []string
}

func (f *webFleet) List(ctx context.Context, ws string) ([]devices.Host, error) {
	hosts, err := f.appFleet.List(ctx, ws)
	if f.secondary != "" {
		extra := f.host
		extra.ID = f.secondary
		hosts = append(hosts, extra)
	}
	return hosts, err
}

func (f *webFleet) Operate(_ context.Context, device devices.Key, frame proto.Frame) (proto.Frame, error) {
	f.last = frame
	if frame.Action == "ports" {
		if device.ID == f.secondary {
			return proto.Frame{}, nil
		}
		return proto.Frame{Rows: f.ports}, nil
	}
	var plan webspec.Plan
	if frame.Action != "hosting" || !frame.RootAccess {
		return proto.Frame{Content: "failed"}, nil
	}
	if e := json.Unmarshal(frame.Data, &plan); e != nil {
		return proto.Frame{}, e
	}
	switch frame.Destination {
	case "proof", "clearProof", "renew":
		if frame.Destination == "clearProof" && plan.CheckHTTPProofs() != nil {
			return proto.Frame{}, errors.New("missing challenge for cleanup verification")
		}
		f.tlsActions = append(f.tlsActions, frame.Destination)
		if frame.Destination == "renew" {
			f.renewals = append(f.renewals, plan.Spec.DeviceID)
			if f.offline == plan.Spec.DeviceID {
				return proto.Frame{}, errors.New("device offline")
			}
		}
		if frame.Destination == "renew" && (plan.Revision != 1 || plan.CheckCertificate() != nil || plan.Spec.Content != "" || plan.Spec.Hosts[0] != "example.com") {
			return proto.Frame{}, errors.New("renewed unapproved draft")
		}
		return proto.Frame{Content: "ready"}, nil
	}
	if frame.Destination == "stop" {
		return proto.Frame{Content: "stopped"}, nil
	}
	if e := plan.Validate(); e != nil {
		return proto.Frame{}, e
	}
	if f.fail {
		return proto.Frame{Content: "failed"}, nil
	}
	return proto.Frame{Content: "running", Revision: strconv.Itoa(plan.Revision)}, nil
}

func TestHosting(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	store := accesspg.New(pool)
	cipher, e := crypto.DeriveEnvelopeCipher("hosting-test-master-key")
	if e != nil {
		t.Fatal(e)
	}
	svc, e := access.New(store, access.Config{Cipher: cipher})
	if e != nil {
		t.Fatal(e)
	}
	host := id.NewDevice().String()
	fleet := &webFleet{appFleet: appFleet{host: devices.Host{ID: host, Online: true, Snapshot: proto.Snapshot{Apps: true, Docker: true}}}}
	apps := &appstore.Service{Fleet: fleet, Cipher: cipher}
	webStore := &ingresspg.Store{Pool: pool, Audit: store.InsertAuditLogTx}
	hosting := &ingress.Service{Apps: apps, Cipher: cipher, Store: webStore}
	srv := httpapi.NewServer(httpapi.Deps{Access: svc, Apps: apps, Hosting: hosting, Devices: &devices.Service{}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	type m = map[string]any
	boot := doJSON(t, srv, "POST", "/api/v1/auth/bootstrap", m{"username": "webadmin", "password": "web-passphrase-2026"}, nil)
	var b api.BootstrapResponse
	decodeJSON(t, boot.Body.Bytes(), &b)
	cookies := []*http.Cookie{findCookie(boot.Result().Cookies(), httpapi.SessionCookieName)}
	address := "https://example.com/api/v1/workspaces/" + b.DefaultWorkspace.Id + "/hosting"
	request := func(body m, status int) api.HostingResult {
		t.Helper()
		rec := doJSON(t, srv, "POST", address, body, cookies)
		if rec.Code != status || rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), "PRIVATE KEY") || strings.Contains(rec.Body.String(), "sample-password") || strings.Contains(rec.Body.String(), "$2a$") {
			t.Fatalf("%d want %d %.150s", rec.Code, status, rec.Body.String())
		}
		var result api.HostingResult
		if status == 200 {
			decodeJSON(t, rec.Body.Bytes(), &result)
		}
		return result
	}
	run := func(action, key string, revision, status int) api.HostingResult {
		t.Helper()
		return request(m{"action": action, "id": key, "revision": revision}, status)
	}
	ca := request(m{"action": "save", "spec": m{"name": "Company", "kind": "authority", "algorithm": "ec384"}}, 200)
	issuedLeaf := request(m{"action": "save", "spec": m{"name": "Wildcard", "kind": "certificate", "type": "ca", "authorityId": ca.Id, "hosts": []string{"*.example.org", "example.org"}}}, 200)
	detail := run("detail", issuedLeaf.Id, 1, 200).History[0].Spec
	if detail.Issuer != "Company" || len(detail.Fingerprint) != 64 || strings.Count(detail.Pem, "BEGIN CERTIFICATE") != 2 {
		t.Fatal("expected a signed chain")
	}
	run("remove", ca.Id, 1, 409)
	run("remove", issuedLeaf.Id, 1, 200)
	run("remove", ca.Id, 1, 200)
	account := request(m{"action": "save", "spec": m{"name": "LE", "kind": "acmeAccount", "acmeEmail": "it@example.org", "acmeTerms": true, "provider": "letsencrypt"}}, 200)
	orderSpec := m{"name": "Pending", "kind": "certificate", "type": "acme", "accountId": account.Id, "validation": "manual", "hosts": []string{"*.example.org"}, "autoRenew": true}
	request(m{"action": "save", "spec": orderSpec}, 400)
	orderSpec["autoRenew"] = false
	order := request(m{"action": "save", "spec": orderSpec}, 200)
	run("remove", account.Id, 1, 409)
	run("remove", order.Id, 1, 200)
	run("remove", account.Id, 1, 200)
	draft := request(m{"action": "save", "spec": m{"name": "offline", "kind": "site", "type": "static", "hosts": []string{"offline.test"}, "content": "hello"}}, 200)
	if !strings.Contains(run("preview", draft.Id, 1, 200).Text, "Preview only: OpenResty") {
		t.Fatal("no draft preview")
	}
	run("apply", draft.Id, 1, 409)
	run("remove", draft.Id, 1, 200)
	gateway := request(m{"action": "save", "spec": m{"name": "west", "kind": "gateway", "deviceId": host, "engine": "openresty", "port": 80, "httpsPort": 443}}, 200)
	cert := request(m{"action": "save", "spec": m{"name": "demo", "kind": "certificate", "type": "self", "hosts": []string{"demo.example.com"}}}, 200)
	site := m{"name": "demo", "kind": "site", "type": "static", "deviceId": host, "hosts": []string{"demo.example.com"}, "tls": "certificate", "certificateId": cert.Id, "content": "<h1>Test</h1>", "username": "test", "forceHttps": true}
	saved := request(m{"action": "save", "spec": site, "password": "sample-password"}, 200)
	workspace, err := id.ParseWorkspace(b.DefaultWorkspace.Id)
	if err != nil {
		t.Fatal(err)
	}
	records, err := hosting.Store.List(t.Context(), appstore.Actor{Workspace: workspace})
	if err != nil || len(records) != 3 {
		t.Fatalf("list: %v", err)
	}
	for _, r := range records {
		if r.Spec.Content != "" || r.Spec.Pem != "" || r.Secret != "" {
			t.Fatal("large payload or secret in list")
		}
	}
	run("apply", saved.Id, 1, 409)
	fleet.ports = []proto.Row{{Name: "0.0.0.0:80", Value: "TCP"}, {Name: "[::]:443", Value: "UDP"}}
	check := request(m{"action": "lookup", "spec": m{"name": "west", "kind": "gateway", "deviceId": host, "engine": "openresty", "port": 80, "httpsPort": 443}}, 200)
	if check.Text != "TCP 80 busy\nTCP 443 free" {
		t.Fatal(check.Text)
	}
	run("apply", gateway.Id, 1, 409)
	if fleet.last.Action != "ports" {
		t.Fatal("occupied port was dispatched")
	}
	fleet.ports = fleet.ports[1:]
	run("apply", gateway.Id, 1, 200)
	request(m{"action": "save", "spec": m{"name": "stream", "deviceId": host, "kind": "site", "type": "tcp", "port": 80, "backends": []string{"127.0.0.1:8081"}}}, 409)
	fleet.ports = []proto.Row{{Name: "0.0.0.0:80", Value: "TCP"}}
	run("apply", gateway.Id, 1, 200)
	if !strings.Contains(run("preview", saved.Id, 1, 200).Text, "ssl_certificate") {
		t.Fatal("missing TLS")
	}
	if run("apply", saved.Id, 1, 200).State != "running" {
		t.Fatal("no confirmation")
	}
	run("remove", cert.Id, 1, 409)
	run("stop", gateway.Id, 1, 409)
	site["content"] = "new document"
	request(m{"action": "save", "id": saved.Id, "revision": 1, "spec": site}, 200)
	request(m{"action": "save", "id": saved.Id, "revision": 1, "spec": site}, 409)
	fleet.fail = true
	if run("apply", saved.Id, 2, 200).State != "failed" {
		t.Fatal("failed deployment was accepted")
	}
	list := doJSON(t, srv, "GET", address, nil, cookies)
	var result api.HostingIndex
	decodeJSON(t, list.Body.Bytes(), &result)
	if len(result.Records) != 3 || result.Records[0].Applied != 1 || strings.Contains(list.Body.String(), "new document") {
		t.Fatalf("wrong deployed revision: %.200s", list.Body.String())
	}
	if len(run("history", saved.Id, 2, 200).History) != 2 {
		t.Fatal("missing history")
	}
	request(m{"action": "restore", "id": saved.Id, "revision": 2, "version": 1}, 200)
	if run("detail", saved.Id, 3, 200).History[0].Spec.Content != "<h1>Test</h1>" {
		t.Fatal("missing restored HTML")
	}
	run("stop", saved.Id, 3, 200)
	run("remove", saved.Id, 3, 200)
	run("remove", cert.Id, 1, 200)
	fleet.fail = false
	leaf, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(leaf)
	if err != nil {
		t.Fatal(err)
	}
	var issueCount, scheduled int
	reject := true
	var due time.Time
	webStore.Schedule = func(_ context.Context, _ pgx.Tx, _, _ string, when time.Time) error {
		scheduled++
		due = when
		return nil
	}
	hosting.Issue = func(_ context.Context, _ *ecdsa.PrivateKey, _ webspec.Spec, stage func([]webspec.HTTPProof) error) (string, string, error) {
		issueCount++
		if err := stage([]webspec.HTTPProof{{Host: "example.com", Token: "challengeTokenDemo", Value: "challengeTokenDemo.challengeResponse"}}); err != nil {
			return "", "", err
		}
		if reject {
			return "", "", errors.New("CA did not validate")
		}
		tmpl := &x509.Certificate{SerialNumber: big.NewInt(int64(issueCount)), DNSNames: []string{"example.com"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Duration(90*24+issueCount) * time.Hour)}
		certDER, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &leaf.PublicKey, leaf)
		if err != nil {
			return "", "", err
		}
		return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})), string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), nil
	}
	free := m{"kind": "site", "type": "static", "name": "free", "deviceId": host, "hosts": []string{"example.com"}, "content": "old", "tls": "acme", "forceHttps": true, "autoRenew": true, "acmeEmail": "admin@example.com", "acmeTerms": true}
	web := request(m{"action": "save", "spec": free}, 200)
	run("preview", web.Id, 1, 200)
	if issueCount != 0 {
		t.Fatal("ordered during preview")
	}
	run("apply", web.Id, 1, 409)
	if strings.Join(fleet.tlsActions, ",") != "proof,clearProof" {
		t.Fatal("challenge was not removed on failure")
	}
	reject = false
	run("apply", web.Id, 1, 200)
	run("apply", web.Id, 1, 200)
	if issueCount != 2 || due.IsZero() {
		t.Fatalf("certificate orders=%d, due=%v", issueCount, due)
	}
	if scheduled != 1 {
		t.Errorf("repeated publication created %d renewal timers", scheduled)
	}
	firstDue := due
	free["hosts"] = []string{"draft.example.com"}
	free["content"] = "pending"
	request(m{"action": "save", "spec": free, "id": web.Id, "revision": 1}, 200)
	if err := hosting.RenewDue(t.Context(), workspace, web.Id, due); err != nil {
		t.Fatal(err)
	}
	if issueCount != 3 || fleet.last.Destination != "renew" {
		t.Fatal("missing renewal")
	}
	res := doJSON(t, srv, "GET", address, nil, cookies)
	if strings.Contains(res.Body.String(), "PRIVATE KEY") || !strings.Contains(res.Body.String(), `"tlsHosts":["example.com"]`) || !strings.Contains(res.Body.String(), `"tlsState":"valid"`) {
		t.Fatal("unexpected public TLS state")
	}
	reject = true
	run("renew", web.Id, 2, 409)
	reject = false
	run("renew", web.Id, 2, 200)
	if issueCount != 5 {
		t.Fatalf("renewal retry reused the previous live certificate: orders=%d", issueCount)
	}
	run("stop", web.Id, 2, 200)
	if err := hosting.RenewDue(t.Context(), workspace, web.Id, firstDue); err != nil || issueCount != 5 {
		t.Fatal("renewed a stopped site")
	}
	run("remove", web.Id, 2, 200)
	account = request(m{"action": "save", "spec": m{"name": "LE", "kind": "acmeAccount", "acmeEmail": "web@example.org", "acmeTerms": true, "provider": "letsencrypt"}}, 200)
	shared := request(m{"action": "save", "spec": m{"name": "shared", "kind": "certificate", "type": "acme", "accountId": account.Id, "validation": "http", "validationDeviceId": host, "hosts": []string{"example.com"}, "autoRenew": true}}, 200)
	run("issue", shared.Id, 1, 200)
	sharedSite := m{"kind": "site", "type": "static", "name": "live", "deviceId": host, "hosts": []string{"example.com"}, "content": "live", "tls": "certificate", "certificateId": shared.Id}
	live := request(m{"action": "save", "spec": sharedSite}, 200)
	run("apply", live.Id, 1, 200)
	fleet.secondary = id.NewDevice().String()
	secondGateway := request(m{"action": "save", "spec": m{"name": "east", "kind": "gateway", "deviceId": fleet.secondary, "engine": "caddy", "port": 80, "httpsPort": 443}}, 200)
	run("apply", secondGateway.Id, 1, 200)
	sharedSite["deviceId"] = fleet.secondary
	live2 := request(m{"action": "save", "spec": sharedSite}, 200)
	run("apply", live2.Id, 1, 200)
	sharedSite["deviceId"] = host
	fleet.renewals = nil
	fleet.offline = fleet.secondary
	sharedSite["content"] = "draft"
	sharedSite["hosts"] = []string{"draft.example.com"}
	delete(sharedSite, "certificateId")
	sharedSite["tls"] = "off"
	request(m{"action": "save", "spec": sharedSite, "id": live.Id, "revision": 1}, 200)
	run("remove", shared.Id, 2, 409)
	if err := hosting.RenewDue(t.Context(), workspace, shared.Id, due); err != nil || fleet.last.Destination != "renew" || issueCount != 7 {
		t.Fatalf("shared renewal failed: %v", err)
	}
	fp := run("detail", shared.Id, 3, 200).History[0].Spec.Fingerprint
	if fp == "" || !strings.Contains(doJSON(t, srv, "GET", address, nil, cookies).Body.String(), `"installedFingerprint":"`+fp+`"`) {
		t.Fatal("missing deployment receipt")
	}
	if len(fleet.renewals) != 2 || !strings.Contains(doJSON(t, srv, "GET", address, nil, cookies).Body.String(), "deployFailed") {
		t.Fatal("missing partial deployment")
	}
	fleet.offline = ""
	retried := run("deployCertificate", shared.Id, 3, 200)
	if retried.State != "deployed" || len(fleet.renewals) != 3 || fleet.renewals[2] != fleet.secondary || issueCount != 7 {
		t.Fatal("retry must only touch the failed server without reissuing")
	}
	if strings.Count(doJSON(t, srv, "GET", address, nil, cookies).Body.String(), `"installedFingerprint":"`+fp+`"`) != 2 {
		t.Fatal("expected two live receipts")
	}
	run("stop", live2.Id, 1, 200)
	run("remove", live2.Id, 1, 200)
	run("stop", secondGateway.Id, 1, 200)
	run("remove", secondGateway.Id, 1, 200)
	reject = true
	run("renew", shared.Id, 3, 409)
	if run("detail", shared.Id, 3, 200).History[0].Spec.Fingerprint != fp {
		t.Fatal("failed order replaced the last valid material")
	}
	run("stop", live.Id, 2, 200)
	run("remove", live.Id, 2, 200)
	request(m{"action": "editCertificate", "id": shared.Id, "revision": 3, "spec": m{"kind": "certificate", "name": "Renamed", "autoRenew": false}}, 200)
	if err := hosting.RenewDue(t.Context(), workspace, shared.Id, due); err != nil || issueCount != 8 {
		t.Fatal("disabled renewal accepted an old job")
	}
	if run("detail", shared.Id, 4, 200).History[0].Spec.Fingerprint != fp {
		t.Fatal("edit discarded key material")
	}
	run("remove", shared.Id, 4, 200)
	run("remove", account.Id, 1, 200)
	reject = false
	issuer := hosting.Issue
	var keys []*ecdsa.PrivateKey
	hosting.Issue = func(ctx context.Context, k *ecdsa.PrivateKey, v webspec.Spec, stage func([]webspec.HTTPProof) error) (string, string, error) {
		if !v.ACMETerms || v.ACMEEmail != "" || v.AccountID != "" {
			t.Fatal("unexpected managed account metadata")
		}
		keys = append(keys, k)
		return issuer(ctx, k, v, stage)
	}
	managed := m{"kind": "certificate", "name": "managed", "type": "acme", "validation": "http", "validationDeviceId": host, "hosts": []string{"example.com"}, "autoRenew": true}
	request(m{"action": "save", "spec": managed}, 400)
	managed["acmeTerms"] = true
	managed["acmeEmail"] = "unexpected@example.org"
	request(m{"action": "save", "spec": managed}, 400)
	delete(managed, "acmeEmail")
	first := request(m{"action": "save", "spec": managed}, 200)
	var count int
	if e := pool.QueryRow(t.Context(), "SELECT count(*) FROM ingress.acme_accounts WHERE workspace_id=$1 AND email=''", workspace).Scan(&count); e != nil || count != 0 || len(keys) != 0 {
		t.Fatal("created account before issuance")
	}
	run("issue", first.Id, 1, 200)
	if e := hosting.RenewDue(t.Context(), workspace, first.Id, due); e != nil {
		t.Fatal(e)
	}
	managed["name"] = "another"
	second := request(m{"action": "save", "spec": managed}, 200)
	run("issue", second.Id, 1, 200)
	if len(keys) != 3 || !keys[0].Equal(keys[1]) || !keys[0].Equal(keys[2]) {
		t.Fatal("managed certificates did not reuse the workspace key")
	}
	run("remove", first.Id, 3, 200)
	run("remove", second.Id, 2, 200)
	run("stop", gateway.Id, 1, 200)
	run("remove", gateway.Id, 1, 200)
	team := doJSON(t, srv, "POST", "https://example.com/api/v1/workspaces", m{"name": "Hosting Team"}, cookies)
	if team.Code != http.StatusCreated {
		t.Fatalf("create workspace: %d", team.Code)
	}
	var secondWS struct{ ID string }
	decodeJSON(t, team.Body.Bytes(), &secondWS)
	address = "https://example.com/api/v1/workspaces/" + secondWS.ID + "/hosting"
	otherGateway := request(m{"action": "save", "spec": m{"name": "other", "kind": "gateway", "deviceId": host, "engine": "openresty", "port": 80, "httpsPort": 443}}, 200)
	fleet.ports = nil
	run("apply", otherGateway.Id, 1, 200)
	other := request(m{"action": "save", "spec": managed}, 200)
	run("issue", other.Id, 1, 200)
	if len(keys) != 4 || keys[0].Equal(keys[3]) {
		t.Fatal("managed accounts shared a key across workspaces")
	}
}
