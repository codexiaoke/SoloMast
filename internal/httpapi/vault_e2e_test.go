package httpapi_test

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

func TestVaultSessionAndEntries(t *testing.T) {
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
	srv := httpapi.NewServer(httpapi.Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Access: svc, Vault: access.NewVault(svc, store)})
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
	ownerCookies := cookies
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
}
