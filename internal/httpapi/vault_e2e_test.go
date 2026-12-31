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
	"solomast/internal/connections"
	connectionspg "solomast/internal/connections/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

func TestVaultSessionAndConnections(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	store := accesspg.New(pool)
	cipher, err := crypto.DeriveEnvelopeCipher("test-vault-encryption-key")
	if err != nil {
		t.Fatal(err)
	}
	svc, err := access.New(store, access.Config{Cipher: cipher})
	if err != nil {
		t.Fatal(err)
	}
	probe := func(_ context.Context, _ connections.Settings, f map[string]string) []connections.Check {
		state := "ok"
		if f["token"] == "bad" {
			state = "denied"
		}
		return []connections.Check{{Capability: "zones", State: state}}
	}
	links := &connections.Service{Vault: access.NewVault(svc, store), Store: &connectionspg.Store{Pool: pool, Audit: store.InsertAuditLogTx, Check: accesspg.RequireVaultSession}, Probe: probe}
	srv := httpapi.NewServer(httpapi.Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Access: svc, Connections: links})
	type m = map[string]any
	login := m{"username": "vaultadmin", "password": "login-passphrase-2026"}
	boot := doJSON(t, srv, "POST", "/api/v1/auth/bootstrap", login, nil)
	var b generated.BootstrapResponse
	decodeJSON(t, boot.Body.Bytes(), &b)
	ws := b.DefaultWorkspace.Id
	cookies := []*http.Cookie{findCookie(boot.Result().Cookies(), httpapi.SessionCookieName)}
	path := "/api/v1/workspaces/" + ws
	request := func(route string, body m, status int) m {
		t.Helper()
		method := "GET"
		if body != nil {
			method = "POST"
		}
		res := doJSON(t, srv, method, "https://example.com"+path+route, body, cookies)
		if res.Code != status {
			t.Fatalf("%s: got %d want %d: %s", route, res.Code, status, res.Body.String())
		}
		if res.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cacheable vault response")
		}
		if route != "/vault/reveal" && strings.Contains(res.Body.String(), "sensitive-input") {
			t.Fatal("response leak")
		}
		var out m
		decodeJSON(t, res.Body.Bytes(), &out)
		return out
	}
	if res := doJSON(t, srv, "GET", path+"/vault", nil, cookies); res.Code != 403 {
		t.Fatal("public plaintext transport", res.Code)
	}
	lock := "/vault/session"
	edit := "/vault/entries"
	show := "/vault/reveal"
	conn := "/connections"
	secret := "sensitive-input-vault-2026"
	request(lock, m{"action": "setup", "loginPassword": "wrong", "password": login["password"]}, 403)
	request(lock, m{"action": "setup", "loginPassword": login["password"], "password": login["password"]}, 400)
	request(lock, m{"action": "setup", "loginPassword": login["password"], "password": secret}, 200)
	item, ok := request(edit, m{"action": "create", "kind": "login", "scope": "personal", "name": "Example", "revealable": true, "fields": m{"username": "account", "password": "sensitive-input"}}, 200)["id"].(string)
	if !ok {
		t.Fatal("missing entry ID")
	}
	if _, e := svc.ResolveSecretValue(t.Context(), id.UserID(b.User.Id), id.WorkspaceID(ws), id.SecretID(item)); e == nil {
		t.Fatal("machine resolver opened private item")
	}
	request(edit, m{"action": "create", "kind": "login", "scope": "project", "name": "Example", "projectId": id.NewProject(), "revealable": true, "fields": m{"username": "account", "password": "sensitive-input"}}, 400)
	if entries, ok := request("/vault", nil, 200)["entries"].([]any); !ok || len(entries) != 1 {
		t.Fatal("catalog")
	}
	reveal := m{"id": item, "revision": 1}
	if values, ok := request(show, reveal, 200)["fields"].(m); !ok || values["password"] != "sensitive-input" {
		t.Fatal("wrong password")
	}
	request(lock, m{"action": "lock"}, 200)
	request(show, reveal, 403)
	request(lock, m{"action": "touch"}, 403)
	request(lock, m{"action": "unlock", "password": "incorrect-password"}, 403)
	request(lock, m{"action": "unlock", "password": secret}, 200)
	request(edit, m{"action": "trash", "id": item, "revision": 1}, 200)
	request(show, m{"id": item, "revision": 2}, 403)
	request(edit, m{"action": "restore", "id": item, "revision": 1}, 409)
	request(edit, m{"action": "restore", "id": item, "revision": 2}, 200)
	request(conn, m{"action": "save", "secretId": item, "name": "personal", "service": "dns"}, 403)
	token := request(edit, m{"action": "create", "kind": "token", "scope": "workspace", "name": "CF", "provider": "cloudflare", "fields": m{"token": "sensitive-input-2"}}, 200)["id"]
	request(show, m{"id": token, "revision": 1}, 403)
	request(conn, m{"action": "save", "secretId": token, "name": "Missing project", "service": "dns", "projectId": id.NewProject()}, 400)
	expired := request(edit, m{"action": "create", "kind": "token", "provider": "cloudflare", "scope": "personal", "name": "Expired", "expires": "2001-01-01", "fields": m{"token": "expired-token"}}, 200)["id"]
	request(conn, m{"action": "save", "secretId": expired, "name": "Expired", "service": "dns"}, 403)
	request(edit, m{"action": "trash", "id": expired, "revision": 1}, 200)
	request(edit, m{"action": "purge", "id": expired, "revision": 2}, 200)
	link := request(conn, m{"action": "save", "secretId": token, "name": "Cloudflare", "service": "dns"}, 200)["id"]
	request(conn, m{"action": "check", "id": link, "revision": 1}, 200)
	if items, ok := request(conn, nil, 200)["items"].([]any); !ok || len(items) != 1 {
		t.Fatal("link missing")
	}
	request(edit, m{"action": "trash", "id": token, "revision": 1}, 409)
	request(edit, m{"action": "rotate", "id": token, "revision": 1, "fields": m{"token": "bad"}}, 409)
	request(edit, m{"action": "rotate", "id": token, "revision": 1, "fields": m{"token": "sensitive-input-3"}}, 200)
	request(conn, m{"action": "disable", "id": link, "revision": 2}, 200)
	request(conn, m{"action": "check", "id": link, "revision": 3}, 409)
	request(conn, m{"action": "remove", "id": link, "revision": 3}, 200)
	request(edit, m{"action": "trash", "id": token, "revision": 2}, 200)
	request(edit, m{"action": "purge", "id": token, "revision": 3}, 200)
	// A member may use a service credential without permission to view or replace it.
	member := id.NewUser().String()
	if _, err = pool.Exec(t.Context(), "INSERT INTO access.users (id,username,password_hash,role) SELECT $1,'vaultmember',password_hash,'member' FROM access.users WHERE id=$2", member, b.User.Id); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(t.Context(), "INSERT INTO access.workspace_members(workspace_id,user_id,role) VALUES ($1,$2,'member')", ws, member); err != nil {
		t.Fatal(err)
	}
	memberSession := doJSON(t, srv, "POST", "/api/v1/auth/login", m{"username": "vaultmember", "password": login["password"]}, nil)
	ownerCookies := cookies
	memberCookies := []*http.Cookie{findCookie(memberSession.Result().Cookies(), httpapi.SessionCookieName)}
	shared := request(edit, m{"action": "create", "kind": "token", "scope": "workspace", "name": "Shared", "provider": "github", "revealable": true, "fields": m{"token": "sensitive-input-4"}}, 200)["id"]
	request(edit, m{"action": "grant", "id": item, "revision": 3, "grants": []m{{"userId": member, "view": true}}}, 403)
	request(edit, m{"action": "grant", "id": shared, "revision": 1, "grants": []m{{"userId": member, "use": true}}}, 200)
	cookies = memberCookies
	request(conn, nil, 403)
	request(lock, m{"action": "setup", "loginPassword": login["password"], "password": secret}, 200)
	if entries, ok := request("/vault", nil, 200)["entries"].([]any); !ok || len(entries) != 1 {
		t.Fatal("member catalog")
	}
	request(show, m{"id": item, "revision": 3}, 403)
	request(show, m{"id": shared, "revision": 2}, 403)
	request(edit, m{"action": "disable", "id": shared, "revision": 2}, 403)
	memberLink := request(conn, m{"action": "save", "secretId": shared, "name": "Shared GitHub", "service": "repos"}, 200)["id"]
	cookies = ownerCookies
	if entries, ok := request("/vault", nil, 200)["entries"].([]any); !ok || len(entries) != 2 {
		t.Fatal("owner catalog")
	} else if entry, ok := entries[0].(m); !ok || entry["name"] != "Shared" {
		t.Fatal("shared item missing")
	} else if usage, ok := entry["usage"].([]any); !ok || len(usage) != 1 || usage[0] != "Shared GitHub" {
		t.Fatal("missing dependency")
	}
	request(edit, m{"action": "grant", "id": shared, "revision": 2, "grants": []m{}}, 200)
	cookies = memberCookies
	request(conn, m{"action": "check", "id": memberLink, "revision": 1}, 403)
	request(conn, m{"action": "remove", "id": memberLink, "revision": 1}, 200)
	cookies = ownerCookies
	second := doJSON(t, srv, "POST", "/api/v1/auth/login", login, nil)
	cookies = []*http.Cookie{findCookie(second.Result().Cookies(), httpapi.SessionCookieName)}
	request(show, m{"id": item, "revision": 3}, 403)
	request(lock, m{"action": "unlock", "password": secret}, 200)
	cookies = ownerCookies
	request(lock, m{"action": "change", "currentPassword": secret, "password": "alternate-passphrase"}, 200)
	cookies = []*http.Cookie{findCookie(second.Result().Cookies(), httpapi.SessionCookieName)}
	request(show, m{"id": item, "revision": 3}, 403)
	cookies = ownerCookies
	request("/vault", nil, 200)
	var count int
	err = pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM access.vault_items WHERE workspace_id=$1 AND (metadata::text||ciphertext) LIKE '%sensitive-input%')+(SELECT count(*) FROM access.audit_logs WHERE workspace_id=$1 AND details::text LIKE '%sensitive-input%')`, ws).Scan(&count)
	if err != nil || count != 0 {
		t.Fatal("plaintext persisted", err)
	}
	if _, err = pool.Exec(t.Context(), "UPDATE access.vault_unlocks SET expires_at=now()-interval '1 second' WHERE workspace_id=$1", ws); err != nil {
		t.Fatal(err)
	}
	request(show, m{"id": item, "revision": 3}, 403)
	request(conn, nil, 403)
}
