package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/errtrack"
	errtrackpg "solomast/internal/errtrack/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/notify"
	notifypg "solomast/internal/notify/pgstore"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/pgdb"
	"solomast/internal/projects"
	projectspg "solomast/internal/projects/pgstore"
)

func doIngest(t *testing.T, h http.Handler, key string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal ingest payload: %v", err)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/ingest/errors", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("X-SoloMast-Error-Key", key)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestErrTrackIngestGroupingScrubbingRegressionAndTaskE2E(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	clk := clock.Real()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cipher, err := crypto.DeriveEnvelopeCipher("solomast-errtrack-e2e-master-key-1234567890")
	if err != nil {
		t.Fatalf("derive cipher: %v", err)
	}

	accessStore := accesspg.New(pool)
	accessSvc, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("init access: %v", err)
	}
	projectsSvc, err := projects.New(projectspg.New(pool, projectspg.TxHooks{}), accessSvc, clk)
	if err != nil {
		t.Fatalf("init projects: %v", err)
	}
	notifySvc, err := notify.New(notifypg.New(pool, accessStore.InsertAuditLogTx, nil), accessSvc, cipher, clk)
	if err != nil {
		t.Fatalf("init notify: %v", err)
	}
	errtrackSvc, err := errtrack.New(
		errtrackpg.New(pool, accessStore.InsertAuditLogTx),
		accessSvc,
		&testProjectsFeedbackBridge{svc: projectsSvc},
		clk,
	)
	if err != nil {
		t.Fatalf("init errtrack: %v", err)
	}
	errtrackSvc.SetAlertHook(func(hookCtx context.Context, ev errtrack.AlertEvent) {
		kind := "error.new"
		if ev.Regressed {
			kind = "error.regressed"
		}
		_, _ = notifySvc.Dispatch(hookCtx, notify.DispatchInput{
			WorkspaceID: ev.WorkspaceID,
			Category:    notify.CategorySystem,
			EventType:   kind,
			Severity:    notify.SeverityWarn,
			Title:       ev.Issue.ShortCode + ": " + ev.Issue.Title,
			LinkPath:    "/errors?issueId=" + ev.Issue.ID,
		})
	})

	handler := httpapi.NewServer(httpapi.Deps{
		Logger:   logger,
		DB:       pool,
		Clock:    clk,
		Access:   accessSvc,
		Projects: projectsSvc,
		Notify:   notifySvc,
		ErrTrack: errtrackSvc,
	})

	// 1. Bootstrap workspace & create project.
	bootRec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{
		"username":      "erradmin",
		"password":      "StrongPass!234",
		"workspaceName": "Personal",
	}, nil)
	if bootRec.Code != http.StatusCreated {
		t.Fatalf("bootstrap: %d %s", bootRec.Code, bootRec.Body.String())
	}
	cookies := bootRec.Result().Cookies()
	var boot struct {
		DefaultWorkspace struct {
			ID string `json:"id"`
		} `json:"defaultWorkspace"`
	}
	decodeJSON(t, bootRec.Body.Bytes(), &boot)
	wsID := boot.DefaultWorkspace.ID

	prjRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects", map[string]any{
		"name": "ClipNote",
	}, cookies)
	if prjRec.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", prjRec.Code, prjRec.Body.String())
	}
	var prj struct {
		ID string `json:"id"`
	}
	decodeJSON(t, prjRec.Body.Bytes(), &prj)

	// 2. Enable error tracking source and capture one-time ingest key.
	srcRec := doJSON(t, handler, http.MethodPut, "/api/v1/workspaces/"+wsID+"/projects/"+prj.ID+"/error-source", map[string]any{
		"enabled":            true,
		"dailyLimit":         100,
		"retentionDays":      30,
		"sampleRate":         1.0,
		"notifyOnNew":        true,
		"notifyOnRegression": true,
	}, cookies)
	if srcRec.Code != http.StatusOK {
		t.Fatalf("upsert source: %d %s", srcRec.Code, srcRec.Body.String())
	}
	var srcResp struct {
		IngestKey string `json:"ingestKey"`
	}
	decodeJSON(t, srcRec.Body.Bytes(), &srcResp)
	if !strings.HasPrefix(srcResp.IngestKey, "sm_err_") {
		t.Fatalf("expected sm_err_ key, got %q", srcResp.IngestKey)
	}

	// 3. Ingest an event containing sensitive secrets & verify server-side scrubbing.
	ing1 := doIngest(t, handler, srcResp.IngestKey, map[string]any{
		"clientEventId":  "evt-dedup-001",
		"exceptionType":  "TypeError",
		"message":        "Request failed with Bearer secret_jwt_token_999 and postgres://admin:hunter2@db.internal:5432/prod",
		"stackTrace":     "TypeError: Request failed\n    at exportPdf (src/editor/export.ts:142:9)\n    at onClick (src/App.tsx:20:3)",
		"level":          "error",
		"platform":       "web",
		"environment":    "production",
		"releaseVersion": "v1.1.0",
		"userId":         "alice@example.com",
		"tags": map[string]string{
			"authorization": "Bearer leaked",
			"browser":       "Safari 18",
		},
		"context": map[string]any{
			"requestUrl": "https://app.example.com/export?token=topsecret123",
		},
	})
	if ing1.Code != http.StatusCreated {
		t.Fatalf("ingest1: %d %s", ing1.Code, ing1.Body.String())
	}
	var res1 struct {
		IssueID      string `json:"issueId"`
		Deduplicated bool   `json:"deduplicated"`
		IsNewIssue   bool   `json:"isNewIssue"`
	}
	decodeJSON(t, ing1.Body.Bytes(), &res1)
	if !res1.IsNewIssue || res1.Deduplicated {
		t.Fatalf("unexpected ingest1 result: %+v", res1)
	}

	// 4. Retry with identical clientEventId -> deduplicated without incrementing eventCount.
	ingDup := doIngest(t, handler, srcResp.IngestKey, map[string]any{
		"clientEventId":  "evt-dedup-001",
		"exceptionType":  "TypeError",
		"message":        "Request failed",
		"stackTrace":     "    at exportPdf (src/editor/export.ts:142:9)",
		"releaseVersion": "v1.1.0",
	})
	if ingDup.Code != http.StatusCreated {
		t.Fatalf("ingest dup: %d %s", ingDup.Code, ingDup.Body.String())
	}
	var resDup struct {
		IssueID      string `json:"issueId"`
		Deduplicated bool   `json:"deduplicated"`
	}
	decodeJSON(t, ingDup.Body.Bytes(), &resDup)
	if !resDup.Deduplicated || resDup.IssueID != res1.IssueID {
		t.Fatalf("expected deduplicated on same issue, got %+v", resDup)
	}

	// 5. Inspect issue detail -> confirm secrets scrubbed and raw email never leaked.
	detailRec := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+wsID+"/errors/"+res1.IssueID, nil, cookies)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("get issue: %d %s", detailRec.Code, detailRec.Body.String())
	}
	bodyStr := detailRec.Body.String()
	for _, secret := range []string{"secret_jwt_token_999", "hunter2", "topsecret123", "Bearer leaked", "alice@example.com"} {
		if strings.Contains(bodyStr, secret) {
			t.Fatalf("sensitive string %q leaked in issue detail: %s", secret, bodyStr)
		}
	}

	// 6. Send synthetic test event -> excluded from default production listing.
	testRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects/"+prj.ID+"/error-source/test-event", nil, cookies)
	if testRec.Code != http.StatusCreated {
		t.Fatalf("send test event: %d %s", testRec.Code, testRec.Body.String())
	}
	prodList := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+wsID+"/errors", nil, cookies)
	var prodPage struct {
		Items []struct {
			ID         string `json:"id"`
			EventCount int64  `json:"eventCount"`
		} `json:"items"`
		Stats struct {
			OpenCount int64 `json:"openCount"`
		} `json:"stats"`
	}
	decodeJSON(t, prodList.Body.Bytes(), &prodPage)
	if len(prodPage.Items) != 1 || prodPage.Items[0].EventCount != 1 || prodPage.Stats.OpenCount != 1 {
		t.Fatalf("expected 1 production issue with count 1, got %+v", prodPage)
	}

	// 7. Resolve issue at v1.2.0 -> late v1.1.0 event does NOT regress; v1.2.0 event DOES regress!
	updRec := doJSON(t, handler, http.MethodPatch, "/api/v1/workspaces/"+wsID+"/errors/"+res1.IssueID, map[string]any{
		"status":          "resolved",
		"resolvedRelease": "v1.2.0",
	}, cookies)
	if updRec.Code != http.StatusOK {
		t.Fatalf("resolve issue: %d %s", updRec.Code, updRec.Body.String())
	}

	lateRec := doIngest(t, handler, srcResp.IngestKey, map[string]any{
		"exceptionType":  "TypeError",
		"message":        "Request failed",
		"stackTrace":     "    at exportPdf (src/editor/export.ts:142:9)",
		"releaseVersion": "v1.1.0",
	})
	var lateRes struct {
		Regressed bool `json:"regressed"`
	}
	decodeJSON(t, lateRec.Body.Bytes(), &lateRes)
	if lateRes.Regressed {
		t.Fatalf("late event from v1.1.0 should not regress v1.2.0 fix")
	}

	regRec := doIngest(t, handler, srcResp.IngestKey, map[string]any{
		"exceptionType":  "TypeError",
		"message":        "Request failed",
		"stackTrace":     "    at exportPdf (src/editor/export.ts:142:9)",
		"releaseVersion": "v1.2.0",
		"userId":         "bob@example.com",
	})
	var regRes struct {
		Regressed bool `json:"regressed"`
	}
	decodeJSON(t, regRec.Body.Bytes(), &regRes)
	if !regRes.Regressed {
		t.Fatalf("event on v1.2.0 should trigger regression")
	}

	// 8. Verify 2 notifications dispatched (1 new + 1 regressed, 0 for synthetic test or dedup).
	notifRec := doJSON(t, handler, http.MethodGet, "/api/v1/notifications", nil, cookies)
	var notifPage struct {
		Total int64 `json:"total"`
	}
	decodeJSON(t, notifRec.Body.Bytes(), &notifPage)
	if notifPage.Total != 2 {
		t.Fatalf("expected 2 notifications (new + regressed), got %d", notifPage.Total)
	}

	// 9. Convert error issue into a real project work item.
	convRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/errors/"+res1.IssueID+"/convert-task", map[string]any{
		"priority": "high",
	}, cookies)
	if convRec.Code != http.StatusOK {
		t.Fatalf("convert task: %d %s", convRec.Code, convRec.Body.String())
	}
	var convIssue struct {
		Status           string  `json:"status"`
		LinkedWorkItemID *string `json:"linkedWorkItemId"`
	}
	decodeJSON(t, convRec.Body.Bytes(), &convIssue)
	if convIssue.LinkedWorkItemID == nil || *convIssue.LinkedWorkItemID == "" || convIssue.Status != "in_progress" {
		t.Fatalf("unexpected converted issue: %+v", convIssue)
	}

	// 10. Rotate ingest key -> old key rejected with 401, new key accepted.
	rotRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects/"+prj.ID+"/error-source/rotate-key", nil, cookies)
	if rotRec.Code != http.StatusOK {
		t.Fatalf("rotate key: %d %s", rotRec.Code, rotRec.Body.String())
	}
	var rotResp struct {
		IngestKey string `json:"ingestKey"`
	}
	decodeJSON(t, rotRec.Body.Bytes(), &rotResp)

	oldKeyRec := doIngest(t, handler, srcResp.IngestKey, map[string]any{"message": "should fail"})
	if oldKeyRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for rotated old key, got %d", oldKeyRec.Code)
	}
	newKeyRec := doIngest(t, handler, rotResp.IngestKey, map[string]any{"message": "accepted with new key"})
	if newKeyRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for new key, got %d: %s", newKeyRec.Code, newKeyRec.Body.String())
	}
}

func TestErrTrackSecurityHardeningE2E(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	clk := clock.Real()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cipher, err := crypto.DeriveEnvelopeCipher("solomast-errtrack-sec-master-key-1234567890")
	if err != nil {
		t.Fatalf("derive cipher: %v", err)
	}

	accessStore := accesspg.New(pool)
	accessSvc, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("init access: %v", err)
	}
	projectsSvc, err := projects.New(projectspg.New(pool, projectspg.TxHooks{}), accessSvc, clk)
	if err != nil {
		t.Fatalf("init projects: %v", err)
	}
	notifySvc, err := notify.New(notifypg.New(pool, accessStore.InsertAuditLogTx, nil), accessSvc, cipher, clk)
	if err != nil {
		t.Fatalf("init notify: %v", err)
	}
	errtrackSvc, err := errtrack.New(errtrackpg.New(pool, accessStore.InsertAuditLogTx), accessSvc, nil, clk)
	if err != nil {
		t.Fatalf("init errtrack: %v", err)
	}
	errtrackSvc.SetAlertHook(func(hookCtx context.Context, ev errtrack.AlertEvent) {
		_, _ = notifySvc.Dispatch(hookCtx, notify.DispatchInput{
			WorkspaceID: ev.WorkspaceID,
			Category:    notify.CategorySystem,
			EventType:   "error.new",
			Severity:    notify.SeverityWarn,
			Title:       ev.Issue.ShortCode + ": " + ev.Issue.Title,
		})
	})

	handler := httpapi.NewServer(httpapi.Deps{
		Logger:   logger,
		DB:       pool,
		Clock:    clk,
		Access:   accessSvc,
		Projects: projectsSvc,
		Notify:   notifySvc,
		ErrTrack: errtrackSvc,
	})

	bootRec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{
		"username":      "secadmin",
		"password":      "StrongPass!234",
		"workspaceName": "Personal",
	}, nil)
	cookies := bootRec.Result().Cookies()
	var boot struct {
		DefaultWorkspace struct {
			ID string `json:"id"`
		} `json:"defaultWorkspace"`
	}
	decodeJSON(t, bootRec.Body.Bytes(), &boot)
	wsID := boot.DefaultWorkspace.ID

	prjRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects", map[string]any{"name": "WebApp"}, cookies)
	var prj struct {
		ID string `json:"id"`
	}
	decodeJSON(t, prjRec.Body.Bytes(), &prj)

	srcRec := doJSON(t, handler, http.MethodPut, "/api/v1/workspaces/"+wsID+"/projects/"+prj.ID+"/error-source", map[string]any{
		"enabled":            true,
		"dailyLimit":         100,
		"retentionDays":      30,
		"sampleRate":         1.0,
		"notifyOnNew":        true,
		"notifyOnRegression": true,
		"allowedOrigins":     []string{"https://clipnote.app"},
	}, cookies)
	if srcRec.Code != http.StatusOK {
		t.Fatalf("upsert source with origins: %d %s", srcRec.Code, srcRec.Body.String())
	}
	var srcResp struct {
		IngestKey string `json:"ingestKey"`
	}
	decodeJSON(t, srcRec.Body.Bytes(), &srcResp)

	sendWithOrigin := func(key, origin string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/ingest/errors", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("X-SoloMast-Error-Key", key)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		req.RemoteAddr = "198.51.100.10:12345"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// 1. CORS preflight OPTIONS returns 204 with matching origin header.
	optReq := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, "/api/v1/ingest/errors", nil)
	optReq.Header.Set("Origin", "https://clipnote.app")
	optRec := httptest.NewRecorder()
	handler.ServeHTTP(optRec, optReq)
	if optRec.Code != http.StatusNoContent || optRec.Header().Get("Access-Control-Allow-Origin") != "https://clipnote.app" {
		t.Fatalf("unexpected preflight response: %d %v", optRec.Code, optRec.Header())
	}

	// 2. Evil or missing Origin rejected with 403 ORIGIN_NOT_ALLOWED.
	if rec := sendWithOrigin(srcResp.IngestKey, "https://evil.attacker", map[string]any{"message": "forged"}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for evil origin, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec := sendWithOrigin(srcResp.IngestKey, "", map[string]any{"message": "no origin"}); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for missing origin, got %d: %s", rec.Code, rec.Body.String())
	}

	// 3. Oversized > 64 KiB payload rejected with 413 REQUEST_BODY_TOO_LARGE.
	giant := strings.Repeat("A", 70*1024)
	if rec := sendWithOrigin(srcResp.IngestKey, "https://clipnote.app", map[string]any{"message": "big", "stackTrace": giant}); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for >64 KiB payload, got %d", rec.Code)
	}

	// 4. External isTest:true is ignored (counted as real production event) and alert storm is throttled at 5.
	for i := range 8 {
		rec := sendWithOrigin(srcResp.IngestKey, "https://clipnote.app", map[string]any{
			"exceptionType": "FloodErr" + string(rune('A'+i)),
			"message":       "randomized flood message " + string(rune('A'+i)),
			"isTest":        true,
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("flood %d failed: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	listRec := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+wsID+"/errors", nil, cookies)
	var errPage struct {
		Total int64 `json:"total"`
	}
	decodeJSON(t, listRec.Body.Bytes(), &errPage)
	if errPage.Total != 8 {
		t.Fatalf("expected external isTest:true to be forced false (8 prod issues), got %d", errPage.Total)
	}
	notifRec := doJSON(t, handler, http.MethodGet, "/api/v1/notifications", nil, cookies)
	var notifPage struct {
		Total int64 `json:"total"`
	}
	decodeJSON(t, notifRec.Body.Bytes(), &notifPage)
	if notifPage.Total != 5 {
		t.Fatalf("expected alert throttle cap of 5 notifications, got %d", notifPage.Total)
	}

	// 5. Per-IP burst limit blocks 61st request from a single attacker IP in memory with 429.
	var hit429 bool
	for range 65 {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/ingest/errors", bytes.NewReader([]byte(`{"message":"probe"}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-SoloMast-Error-Key", "sm_err_invalid_key_brute_force_probe")
		req.RemoteAddr = "203.0.113.77:55555"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			hit429 = true
			break
		}
	}
	if !hit429 {
		t.Fatalf("expected per-IP rate limiter to return 429 during burst flood")
	}
}
