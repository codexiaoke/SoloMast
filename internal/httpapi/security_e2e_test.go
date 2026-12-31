package httpapi_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/notify"
	notifypg "solomast/internal/notify/pgstore"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/pgdb"
)

func TestAccountSecurityPasswordAuditLogsAndAlertsE2E(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	clk := clock.Real()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cipher, err := crypto.DeriveEnvelopeCipher("solomast-security-e2e-master-key-1234567890")
	if err != nil {
		t.Fatalf("derive cipher: %v", err)
	}

	accessStore := accesspg.New(pool)
	accessSvc, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("init access: %v", err)
	}
	notifySvc, err := notify.New(notifypg.New(pool, accessStore.InsertAuditLogTx, nil), accessSvc, cipher, clk)
	if err != nil {
		t.Fatalf("init notify: %v", err)
	}
	accessSvc.SetSecurityAlertHook(func(hookCtx context.Context, alert access.SecurityAlert) {
		_, _ = notifySvc.Dispatch(hookCtx, notify.DispatchInput{
			WorkspaceID: alert.WorkspaceID,
			Category:    notify.CategorySecurity,
			EventType:   alert.EventType,
			Severity:    notify.SeverityWarn,
			Title:       alert.Title,
			Body:        alert.Body,
			LinkPath:    "/settings?tab=security",
		})
	})

	handler := httpapi.NewServer(httpapi.Deps{
		Logger: logger,
		DB:     pool,
		Clock:  clk,
		Access: accessSvc,
		Notify: notifySvc,
	})

	// 1. Bootstrap account (session 1).
	bootRec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{
		"username":      "secowner",
		"password":      "InitialPass!234",
		"workspaceName": "Personal",
	}, nil)
	if bootRec.Code != http.StatusCreated {
		t.Fatalf("bootstrap: %d %s", bootRec.Code, bootRec.Body.String())
	}
	session1 := bootRec.Result().Cookies()
	var boot struct {
		DefaultWorkspace struct {
			ID string `json:"id"`
		} `json:"defaultWorkspace"`
	}
	decodeJSON(t, bootRec.Body.Bytes(), &boot)
	wsID := boot.DefaultWorkspace.ID

	// 2. Open a second session via normal login.
	login2 := doJSON(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "secowner",
		"password": "InitialPass!234",
	}, nil)
	if login2.Code != http.StatusOK {
		t.Fatalf("login2: %d %s", login2.Code, login2.Body.String())
	}
	session2 := login2.Result().Cookies()

	// 3. Trigger a failed login -> writes audit entry + dispatches security notification.
	badLogin := doJSON(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "secowner",
		"password": "WrongPassword999!",
	}, nil)
	if badLogin.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on bad login, got %d", badLogin.Code)
	}

	// 4. Change password on session 1 with revokeOtherSessions=true.
	badChange := doJSON(t, handler, http.MethodPost, "/api/v1/auth/password", map[string]any{
		"currentPassword":     "WrongOld!123",
		"newPassword":         "RotatedPass!987",
		"revokeOtherSessions": true,
	}, session1)
	if badChange.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong current password, got %d", badChange.Code)
	}

	okChange := doJSON(t, handler, http.MethodPost, "/api/v1/auth/password", map[string]any{
		"currentPassword":     "InitialPass!234",
		"newPassword":         "RotatedPass!987",
		"revokeOtherSessions": true,
	}, session1)
	if okChange.Code != http.StatusOK {
		t.Fatalf("change password failed: %d %s", okChange.Code, okChange.Body.String())
	}
	var chResp struct {
		RevokedOtherSessions int64 `json:"revokedOtherSessions"`
	}
	decodeJSON(t, okChange.Body.Bytes(), &chResp)
	if chResp.RevokedOtherSessions != 1 {
		t.Fatalf("expected 1 revoked other session, got %d", chResp.RevokedOtherSessions)
	}

	// Session 2 must now be unauthorized while Session 1 remains active.
	if me2 := doJSON(t, handler, http.MethodGet, "/api/v1/auth/me", nil, session2); me2.Code != http.StatusUnauthorized {
		t.Fatalf("expected revoked session2 to get 401, got %d", me2.Code)
	}
	if me1 := doJSON(t, handler, http.MethodGet, "/api/v1/auth/me", nil, session1); me1.Code != http.StatusOK {
		t.Fatalf("expected session1 to remain valid, got %d", me1.Code)
	}

	// 5. Verify audit logs include auth events and support result/actionPrefix filtering.
	auditAll := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+wsID+"/audit-logs?actionPrefix=auth.", nil, session1)
	if auditAll.Code != http.StatusOK {
		t.Fatalf("list audit logs: %d %s", auditAll.Code, auditAll.Body.String())
	}
	var allPage struct {
		Total int64 `json:"total"`
		Items []struct {
			Action        string `json:"action"`
			Result        string `json:"result"`
			ActorUsername string `json:"actorUsername"`
		} `json:"items"`
	}
	decodeJSON(t, auditAll.Body.Bytes(), &allPage)
	if allPage.Total < 4 {
		t.Fatalf("expected >=4 auth audit logs, got %d", allPage.Total)
	}

	auditFailed := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+wsID+"/audit-logs?result=failed", nil, session1)
	var failedPage struct {
		Total int64 `json:"total"`
	}
	decodeJSON(t, auditFailed.Body.Bytes(), &failedPage)
	if failedPage.Total < 2 {
		t.Fatalf("expected >=2 failed audit logs (bad login + bad password change), got %d", failedPage.Total)
	}

	// 6. Verify security alerts were dispatched into Unified Message Center (failed login + password changed).
	notifRec := doJSON(t, handler, http.MethodGet, "/api/v1/notifications?category=security", nil, session1)
	var notifPage struct {
		Total int64 `json:"total"`
	}
	decodeJSON(t, notifRec.Body.Bytes(), &notifPage)
	if notifPage.Total < 2 {
		t.Fatalf("expected >=2 security notifications, got %d", notifPage.Total)
	}
}
