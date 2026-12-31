package httpapi_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/appstore"
	apppg "solomast/internal/appstore/pgstore"
	"solomast/internal/devices"
	"solomast/internal/httpapi"
	api "solomast/internal/httpapi/generated"
	"solomast/internal/platform/crypto"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

type appFleet struct {
	host devices.Host
	last proto.Frame
	fail bool
}

func (f *appFleet) List(context.Context, string) ([]devices.Host, error) {
	return []devices.Host{f.host}, nil
}
func (f *appFleet) Operate(_ context.Context, _ devices.Key, frame proto.Frame) (proto.Frame, error) {
	f.last = frame
	result := "running"
	switch frame.Destination {
	case "check":
		result = "ready"
	case "remove":
		result = "removed"
	case "stop":
		result = "stopped"
	case "deploy":
		if f.fail {
			result = "backup_failed"
		}
	}
	return proto.Frame{Content: result}, nil
}

func TestAppStore(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	store := accesspg.New(pool)
	cipher, err := crypto.DeriveEnvelopeCipher("apps-test-master-key")
	if err != nil {
		t.Fatal(err)
	}
	svc, err := access.New(store, access.Config{Cipher: cipher})
	if err != nil {
		t.Fatal(err)
	}
	fleet := &appFleet{host: devices.Host{ID: id.NewDevice().String(), Online: true, Snapshot: proto.Snapshot{Apps: true, Docker: true, Host: "demo", Available: 3 << 30, Free: 5 << 30}}}
	apps := &appstore.Service{Fleet: fleet, Cipher: cipher, Store: &apppg.Store{Pool: pool, Audit: store.InsertAuditLogTx}}
	srv := httpapi.NewServer(httpapi.Deps{Access: svc, Apps: apps, Devices: &devices.Service{}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	type m = map[string]any
	boot := doJSON(t, srv, "POST", "/api/v1/auth/bootstrap", m{"username": "appadmin", "password": "app-passphrase-2026"}, nil)
	var b api.BootstrapResponse
	decodeJSON(t, boot.Body.Bytes(), &b)
	ws := b.DefaultWorkspace.Id
	cookies := []*http.Cookie{findCookie(boot.Result().Cookies(), httpapi.SessionCookieName)}
	url := "https://example.com/api/v1/workspaces/" + ws + "/app-store"
	request := func(body any, status int, out any) {
		t.Helper()
		method := "POST"
		if body == nil {
			method = "GET"
		}
		rec := doJSON(t, srv, method, url, body, cookies)
		if rec.Code != status || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%d != %d: %.220s", rec.Code, status, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"secret":"`) && strings.Contains(rec.Body.String(), "sensitiveExample") {
			t.Fatal("secret disclosure")
		}
		if out != nil {
			decodeJSON(t, rec.Body.Bytes(), out)
		}
	}
	var idx api.AppStoreIndex
	request(nil, 200, &idx)
	if len(idx.Sources) != 1 || len(idx.Devices) != 1 {
		t.Fatal("missing index")
	}
	request(m{"action": "add", "name": "internal", "url": "https://127.0.0.1/index.json"}, 400, nil)
	request(m{"action": "template", "name": "bad", "compose": "services: {db: {privileged: true, image: 'redis:7'}}"}, 400, nil)
	var src api.AppResult
	request(m{"action": "template", "name": "custom", "compose": "services: {db: {image: 'redis:7'}}"}, 200, &src)
	request(m{"action": "forget", "id": src.Id, "generation": 1}, 200, nil)
	var res api.AppResult
	change := m{"action": "preview", "name": "example", "sourceId": "official", "deviceId": fleet.host.ID, "app": "redis", "version": "7.4", "params": m{"PASSWORD": "sensitiveExample", "PORT": "6378"}}
	request(change, 200, &res)
	if !strings.Contains(res.Preview, "6378") || strings.Contains(fleet.last.Content, "sensitiveExample") {
		t.Fatal("unsafe preview")
	}
	change["action"] = "deploy"
	request(change, 409, nil)
	change["proof"] = res.Proof
	request(change, 200, &res)
	if !strings.Contains(fleet.last.Content, "sensitiveExample") || res.State != "running" {
		t.Fatal("credential was not delivered")
	}
	request(change, 409, nil)
	request(nil, 200, &idx)
	i := idx.Instances[0]
	if i.Current.Params["PASSWORD"] != "" || i.Current.Revision != 1 {
		t.Fatal("incorrect revision")
	}
	var reveal api.AppResult
	request(m{"action": "reveal", "id": i.Id, "key": "PASSWORD", "generation": i.Generation}, 200, &reveal)
	if reveal.Secret != "sensitiveExample" {
		t.Fatal("wrong credential")
	}
	request(m{"action": "lock", "id": i.Id, "generation": i.Generation}, 200, nil)
	request(nil, 200, &idx)
	i = idx.Instances[0]
	edit := m{"action": "preview", "id": i.Id, "version": "7.2", "generation": i.Generation}
	request(edit, 409, nil)
	edit["version"] = "7.4"
	edit["compose"] = strings.Replace(i.Current.Compose, "unless-stopped", "always", 1)
	request(edit, 200, &res)
	edit["action"] = "deploy"
	edit["proof"] = res.Proof
	request(edit, 200, &res)
	if !strings.Contains(fleet.last.Content, "sensitiveExample") || fleet.last.Payload == "" {
		t.Fatal("missing prior deployment")
	}
	request(edit, 409, nil)
	request(nil, 200, &idx)
	i = idx.Instances[0]
	if i.Current.Revision != 2 || i.Current.Compose == i.Current.Release.Compose {
		t.Fatal("original template was overwritten")
	}
	fleet.fail = true
	edit["action"] = "preview"
	edit["generation"] = i.Generation
	request(edit, 200, &res)
	edit["action"] = "deploy"
	edit["proof"] = res.Proof
	request(edit, 200, &res)
	request(nil, 200, &idx)
	i = idx.Instances[0]
	if i.State != "backup_failed" || i.Current.Revision != 2 {
		t.Fatal("failed update advanced history")
	}
	request(m{"action": "history", "id": i.Id, "generation": i.Generation}, 200, &res)
	if len(res.History) != 2 {
		t.Fatal("missing history")
	}
	request(m{"action": "remove", "id": i.Id, "generation": i.Generation}, 200, nil)
	request(nil, 200, &idx)
	if len(idx.Instances) != 0 {
		t.Fatal("removed instance still active")
	}
}
