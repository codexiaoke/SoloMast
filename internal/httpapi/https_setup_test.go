package httpapi_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/pgdb"
)

func TestHTTPSSetupEntry(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	cipher, err := crypto.DeriveEnvelopeCipher("test-setup-credential-000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	auth, err := access.New(accesspg.New(pool), access.Config{Cipher: cipher})
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	entry := strings.Repeat("ab", 24)
	srv := httpapi.NewServer(httpapi.Deps{Access: auth, SetupEntry: entry, Logger: slog.New(slog.NewTextHandler(&logs, nil))})
	bootstrap := "https://panel.test/api/v1/auth/bootstrap"
	link := "https://panel.test/entry/" + entry
	user := map[string]string{"username": "owner", "password": "test-owner-01!valid"}
	if res := doJSON(t, srv, "POST", bootstrap, user, nil); res.Code != 403 {
		t.Fatalf("unguarded bootstrap: %d", res.Code)
	}
	for _, path := range []string{"/entry/" + entry, link + "invalid"} {
		if res := doJSON(t, srv, "GET", path, nil, nil); res.Code != 404 {
			t.Fatalf("invalid entry: %d", res.Code)
		}
	}
	res := doJSON(t, srv, "GET", link, nil, nil)
	c := findCookie(res.Result().Cookies(), httpapi.AdminEntryCookieName)
	if res.Code != 302 || c == nil || !c.HttpOnly || !c.Secure || res.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("unsafe initial entry")
	}
	if res = doJSON(t, srv, "POST", "/api/v1/auth/bootstrap", user, []*http.Cookie{c}); res.Code != 403 {
		t.Fatalf("HTTP bootstrap: %d", res.Code)
	}
	res = doJSON(t, srv, "POST", bootstrap, user, []*http.Cookie{c})
	session := findCookie(res.Result().Cookies(), httpapi.SessionCookieName)
	if res.Code != 201 || session == nil || !session.Secure || !session.HttpOnly {
		t.Fatalf("HTTPS bootstrap: %d", res.Code)
	}
	if res = doJSON(t, srv, "GET", link, nil, nil); res.Code != 404 {
		t.Fatal("setup link still active")
	}
	if strings.Contains(logs.String(), entry) {
		t.Fatal("entry credential was logged")
	}
}
