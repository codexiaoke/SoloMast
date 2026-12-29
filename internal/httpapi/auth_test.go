package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/pgdb"
)

type stepClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *stepClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func TestHTTPAuthLifecycleAndAdminEntry(t *testing.T) {
	t.Parallel()

	pool := pgdb.OpenTestPool(t)
	clk := &stepClock{now: time.Date(2026, 12, 29, 18, 0, 0, 0, time.UTC)}
	cipher, err := crypto.DeriveEnvelopeCipher("httpapi-test-master-key-solomast-2026")
	if err != nil {
		t.Fatalf("DeriveEnvelopeCipher: %v", err)
	}
	accessSvc, err := access.New(accesspg.New(pool), access.Config{
		Cipher: cipher,
		Clock:  clk,
	})
	if err != nil {
		t.Fatalf("access.New: %v", err)
	}

	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httpapi.NewServer(httpapi.Deps{
		Version:           "0.1.0-test",
		Logger:            discardLogger,
		DB:                pool,
		Clock:             clk,
		Access:            accessSvc,
		RequireAdminEntry: true,
	})

	// 1. Unauthenticated /auth/me must return 401.
	meUnauth := doJSON(t, srv, http.MethodGet, "/api/v1/auth/me", nil, nil)
	if meUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /auth/me status = %d, want 401", meUnauth.Code)
	}

	// 2. Bootstrap creates super_admin, default workspace, adminEntryPath, and HttpOnly cookie.
	password := "http-e2e-password-2026!"
	bootRec := doJSON(t, srv, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{
		"username":      "founder",
		"password":      password,
		"workspaceName": "Founder Space",
	}, nil)
	if bootRec.Code != http.StatusCreated {
		t.Fatalf("bootstrap status = %d, want 201; body=%s", bootRec.Code, bootRec.Body.String())
	}

	sessionCookie := findCookie(bootRec.Result().Cookies(), httpapi.SessionCookieName)
	if sessionCookie == nil || !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expected HttpOnly SameSite=Lax session cookie, got %+v", sessionCookie)
	}

	var bootResp generated.BootstrapResponse
	decodeJSON(t, bootRec.Body.Bytes(), &bootResp)
	if bootResp.AdminEntryPath == "" {
		t.Fatalf("expected non-empty adminEntryPath")
	}

	// 3. Authenticated /auth/me and /workspaces succeed with session cookie.
	meRec := doJSON(t, srv, http.MethodGet, "/api/v1/auth/me", nil, []*http.Cookie{sessionCookie})
	if meRec.Code != http.StatusOK {
		t.Fatalf("GET /auth/me status = %d, want 200; body=%s", meRec.Code, meRec.Body.String())
	}
	var meResp generated.AuthMeResponse
	decodeJSON(t, meRec.Body.Bytes(), &meResp)
	if meResp.User.Username != "founder" || meResp.DefaultWorkspace.Name != "Founder Space" {
		t.Fatalf("unexpected /auth/me response: %+v", meResp)
	}

	wsRec := doJSON(t, srv, http.MethodGet, "/api/v1/workspaces", nil, []*http.Cookie{sessionCookie})
	if wsRec.Code != http.StatusOK {
		t.Fatalf("GET /workspaces status = %d, want 200", wsRec.Code)
	}

	// 4. Enroll and confirm TOTP via HTTP endpoints.
	setupRec := doJSON(t, srv, http.MethodPost, "/api/v1/auth/totp/setup", nil, []*http.Cookie{sessionCookie})
	if setupRec.Code != http.StatusOK {
		t.Fatalf("POST /auth/totp/setup status = %d, want 200; body=%s", setupRec.Code, setupRec.Body.String())
	}
	var setupResp generated.TotpSetupResponse
	decodeJSON(t, setupRec.Body.Bytes(), &setupResp)

	code1, err := totp.GenerateCodeCustom(setupResp.Secret, clk.Now(), totp.ValidateOpts{
		Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		t.Fatalf("generate totp #1: %v", err)
	}
	confirmRec := doJSON(t, srv, http.MethodPost, "/api/v1/auth/totp/confirm", map[string]any{"code": code1}, []*http.Cookie{sessionCookie})
	if confirmRec.Code != http.StatusOK {
		t.Fatalf("POST /auth/totp/confirm status = %d, want 200; body=%s", confirmRec.Code, confirmRec.Body.String())
	}

	// 5. Logout revokes session immediately and clears cookie.
	logoutRec := doJSON(t, srv, http.MethodPost, "/api/v1/auth/logout", nil, []*http.Cookie{sessionCookie})
	if logoutRec.Code != http.StatusNoContent {
		t.Fatalf("POST /auth/logout status = %d, want 204", logoutRec.Code)
	}
	meAfterLogout := doJSON(t, srv, http.MethodGet, "/api/v1/auth/me", nil, []*http.Cookie{sessionCookie})
	if meAfterLogout.Code != http.StatusUnauthorized {
		t.Fatalf("GET /auth/me after logout status = %d, want 401", meAfterLogout.Code)
	}

	// 6. With RequireAdminEntry=true, login without secure entry returns 404.
	noEntryLogin := doJSON(t, srv, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "founder",
		"password": password,
	}, nil)
	if noEntryLogin.Code != http.StatusNotFound {
		t.Fatalf("login without admin entry status = %d, want 404", noEntryLogin.Code)
	}

	// Wrong entry path returns 404; valid entry path sets HttpOnly entry cookie.
	badEntry := doJSON(t, srv, http.MethodGet, "/entry/wrong-path", nil, nil)
	if badEntry.Code != http.StatusNotFound {
		t.Fatalf("GET /entry/wrong-path status = %d, want 404", badEntry.Code)
	}
	goodEntry := doJSON(t, srv, http.MethodGet, "/entry/"+bootResp.AdminEntryPath, nil, nil)
	if goodEntry.Code != http.StatusFound {
		t.Fatalf("GET /entry/<valid> status = %d, want 302", goodEntry.Code)
	}
	entryCookie := findCookie(goodEntry.Result().Cookies(), httpapi.AdminEntryCookieName)
	if entryCookie == nil || !entryCookie.HttpOnly {
		t.Fatalf("expected HttpOnly entry cookie, got %+v", entryCookie)
	}

	// 7. Login with entry cookie triggers TOTP challenge, then verify completes login.
	loginRec := doJSON(t, srv, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "founder",
		"password": password,
	}, []*http.Cookie{entryCookie})
	if loginRec.Code != http.StatusOK {
		t.Fatalf("POST /auth/login status = %d, want 200; body=%s", loginRec.Code, loginRec.Body.String())
	}
	var loginResp generated.LoginResponse
	decodeJSON(t, loginRec.Body.Bytes(), &loginResp)
	if loginResp.Status != generated.TotpRequired || loginResp.TotpChallengeToken == nil {
		t.Fatalf("expected totp_required, got %+v", loginResp)
	}

	clk.Advance(30 * time.Second)
	code2, err := totp.GenerateCodeCustom(setupResp.Secret, clk.Now(), totp.ValidateOpts{
		Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		t.Fatalf("generate totp #2: %v", err)
	}
	totpRec := doJSON(t, srv, http.MethodPost, "/api/v1/auth/login/totp", map[string]any{
		"challengeToken": *loginResp.TotpChallengeToken,
		"code":           code2,
	}, []*http.Cookie{entryCookie})
	if totpRec.Code != http.StatusOK {
		t.Fatalf("POST /auth/login/totp status = %d, want 200; body=%s", totpRec.Code, totpRec.Body.String())
	}
	sessionCookie2 := findCookie(totpRec.Result().Cookies(), httpapi.SessionCookieName)
	if sessionCookie2 == nil {
		t.Fatalf("expected new session cookie after TOTP login")
	}

	// 8. List sessions and revoke current session via DELETE /auth/sessions/{id}.
	sessListRec := doJSON(t, srv, http.MethodGet, "/api/v1/auth/sessions", nil, []*http.Cookie{sessionCookie2})
	if sessListRec.Code != http.StatusOK {
		t.Fatalf("GET /auth/sessions status = %d, want 200", sessListRec.Code)
	}
	var sessList generated.AuthSessionListResponse
	decodeJSON(t, sessListRec.Body.Bytes(), &sessList)
	if len(sessList.Items) != 1 || !sessList.Items[0].Current {
		t.Fatalf("unexpected sessions list: %+v", sessList.Items)
	}

	delRec := doJSON(t, srv, http.MethodDelete, "/api/v1/auth/sessions/"+sessList.Items[0].Id, nil, []*http.Cookie{sessionCookie2})
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /auth/sessions/{id} status = %d, want 204", delRec.Code)
	}
	afterRevoke := doJSON(t, srv, http.MethodGet, "/api/v1/auth/me", nil, []*http.Cookie{sessionCookie2})
	if afterRevoke.Code != http.StatusUnauthorized {
		t.Fatalf("GET /auth/me after session revoke status = %d, want 401", afterRevoke.Code)
	}
}

func doJSON(t *testing.T, srv http.Handler, method, path string, body any, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		rdr = bytes.NewReader(raw)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func decodeJSON(t *testing.T, data []byte, dst any) {
	t.Helper()
	if err := json.Unmarshal(data, dst); err != nil {
		t.Fatalf("decode JSON %q: %v", string(data), err)
	}
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}
