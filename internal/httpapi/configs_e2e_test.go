package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	configpg "solomast/internal/configs/pgstore"
	"solomast/internal/httpapi"
	api "solomast/internal/httpapi/generated"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

func TestConfigDelivery(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	store := accesspg.New(pool)
	cipher, err := crypto.DeriveEnvelopeCipher("config-test-master-key")
	if err != nil {
		t.Fatal(err)
	}
	svc, err := access.New(store, access.Config{Cipher: cipher})
	if err != nil {
		t.Fatal(err)
	}
	srv := httpapi.NewServer(httpapi.Deps{Access: svc, Configs: &configpg.Store{Pool: pool, Audit: store.InsertAuditLogTx}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	type m = map[string]any
	boot := doJSON(t, srv, "POST", "/api/v1/auth/bootstrap", m{"username": "configadmin", "password": "config-passphrase-2026"}, nil)
	var b api.BootstrapResponse
	decodeJSON(t, boot.Body.Bytes(), &b)
	ws := b.DefaultWorkspace.Id
	p := id.NewProject().String()
	cookies := []*http.Cookie{findCookie(boot.Result().Cookies(), httpapi.SessionCookieName)}
	if _, err = pool.Exec(t.Context(), `INSERT INTO projects.projects(workspace_id,id,name,slug,created_by) VALUES($1,$2,'Demo','demo',$3)`, ws, p, b.User.Id); err != nil {
		t.Fatal(err)
	}
	var service string
	for _, env := range []string{"prod", "test"} {
		service = string(id.NewEnvironmentService())
		if _, err = pool.Exec(t.Context(), `INSERT INTO projects.environment_services(workspace_id,project_id,id,revision,environment,service,device,url,port,method,repository,branch,current_version,git_commit,health,checked_by,last_action,last_result,last_target,agent_id,agent_name)
  VALUES($1,$2,$3,1,$4,'api','','',0,'','','','','','unknown','','','','','','')`, ws, p, service, env); err != nil {
			t.Fatal(err)
		}
	}
	base := "https://example.com/api/v1/workspaces/" + ws
	request := func(suffix string, body any, code int, out any) {
		t.Helper()
		method := "POST"
		if body == nil {
			method = "GET"
		}
		rec := doJSON(t, srv, method, base+"/configurations"+suffix, body, cookies)
		if rec.Code != code || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("got %d expected %d: %s", rec.Code, code, rec.Body.String())
		}
		if out != nil {
			decodeJSON(t, rec.Body.Bytes(), out)
		}
	}
	change := api.ConfigChange{Action: "preview", Entry: api.ConfigEntry{ProjectId: p, Name: "LOG_LEVEL", Format: "variable", Content: "info"}}
	var preview api.ConfigPreview
	request("", change, 200, &preview)
	if len(preview.Impacts) != 2 {
		t.Fatal("missing affected service")
	}
	change.Action = "publish"
	change.Preview = preview.Preview
	request("", change, 200, nil)
	request("", change, 409, nil)
	publish := func(e api.ConfigEntry, baseRev int) {
		t.Helper()
		c := api.ConfigChange{Action: "preview", Entry: e, BaseRevision: baseRev}
		request("", c, 200, &preview)
		c.Action = "publish"
		c.Preview = preview.Preview
		request("", c, 200, nil)
	}
	publish(api.ConfigEntry{Name: "runtime.pollSeconds", Format: "policy", Content: "15"}, 0)
	e := change.Entry
	e.Environment = "prod"
	e.Content = "production-only"
	publish(e, 0)
	var issued api.ConfigIssued
	request("/clients", api.ConfigCredential{Action: "issue", Label: "test", ProjectId: p, Environment: "test", ServiceId: service}, 200, &issued)
	if issued.Token == nil {
		t.Fatal("no token")
	}
	token := *issued.Token
	runtime := func(action, version string, want int) api.ConfigBundle {
		t.Helper()
		payload, _ := json.Marshal(api.ConfigReport{Action: action, Version: version})
		req := httptest.NewRequestWithContext(t.Context(), "POST", base+"/config-runtime", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != want || strings.Contains(rec.Body.String(), "production-only") {
			t.Fatalf("runtime got %d expected %d: %s", rec.Code, want, rec.Body.String())
		}
		var v api.ConfigBundle
		if want == 200 {
			decodeJSON(t, rec.Body.Bytes(), &v)
		}
		return v
	}
	first := runtime("pull", "", 200)
	if first.PollSeconds != 15 || len(first.Files) != 1 || first.Files[0].Content != "info" {
		t.Fatal(first)
	}
	if !runtime("pull", first.Version, 200).Unchanged {
		t.Fatal("unchanged read returned a new release")
	}
	runtime("applied", first.Version, 200)
	e.Environment = "test"
	e.Content = "debug"
	publish(e, 0)
	second := runtime("pull", first.Version, 200)
	if second.Unchanged || second.Files[0].Content != "debug" {
		t.Fatal(second)
	}
	runtime("applied", first.Version, 409)
	runtime("failed", second.Version, 200)
	var index api.ConfigIndex
	request("?projectId="+p, nil, 200, &index)
	if len(index.Clients) != 1 || index.Clients[0].Applied != first.Version || index.Clients[0].Result != "failed" {
		t.Fatal(index.Clients)
	}
	e.Content = ""
	e.Removed = true
	publish(e, 1)
	if !runtime("pull", first.Version, 200).Unchanged {
		t.Fatal("inheritance did not recover original snapshot")
	}
	var history api.ConfigHistory
	request("/history?projectId="+p+"&environment=test&name=LOG_LEVEL", nil, 200, &history)
	if len(history.Items) != 2 || !history.Items[0].Entry.Removed {
		t.Fatal(history)
	}
	request("/clients", api.ConfigCredential{Action: "revoke", ProjectId: p, ClientId: issued.Id}, 200, nil)
	runtime("pull", first.Version, 401)
}
