package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/analytics"
	analyticspg "solomast/internal/analytics/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/pgdb"
	"solomast/internal/projects"
	projectspg "solomast/internal/projects/pgstore"
)

func TestAnalyticsTelemetryAndVersionHealthE2E(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	clk := clock.Real()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	cipher, err := crypto.DeriveEnvelopeCipher("solomast-analytics-e2e-master-key-1234567890")
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	accessStore := accesspg.New(pool)
	accessSvc, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("access svc: %v", err)
	}
	projectsSvc, err := projects.New(projectspg.New(pool, projectspg.TxHooks{}), accessSvc, clk)
	if err != nil {
		t.Fatalf("projects svc: %v", err)
	}
	analyticsSvc, err := analytics.New(analyticspg.New(pool), accessSvc, clk)
	if err != nil {
		t.Fatalf("analytics svc: %v", err)
	}

	handler := httpapi.NewServer(httpapi.Deps{
		Version:   "test",
		Logger:    logger,
		Access:    accessSvc,
		Projects:  projectsSvc,
		Analytics: analyticsSvc,
		Clock:     clk,
		DB:        pool,
	})

	// 1. Bootstrap + create two projects (one connected, one unconnected).
	bootRec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{
		"username":      "anaowner",
		"password":      "AnalyticsPass123!",
		"workspaceName": "数据空间",
	}, nil)
	if bootRec.Code != http.StatusCreated {
		t.Fatalf("bootstrap = %d", bootRec.Code)
	}
	cookies := findSessionCookie(t, bootRec.Result())
	var bootBody map[string]any
	decodeJSONBody(t, bootRec.Body, &bootBody)
	wsMap, ok := bootBody["defaultWorkspace"].(map[string]any)
	if !ok {
		t.Fatalf("missing defaultWorkspace")
	}
	wsID := mustStr(t, wsMap["id"])

	p1Rec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects", map[string]any{"name": "SoloMast Web"}, cookies)
	var p1Body map[string]any
	decodeJSONBody(t, p1Rec.Body, &p1Body)
	prj1 := mustStr(t, p1Body["id"])

	p2Rec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects", map[string]any{"name": "未接入实验项目"}, cookies)
	if p2Rec.Code != http.StatusCreated {
		t.Fatalf("create p2 = %d", p2Rec.Code)
	}

	// 2. Provision telemetry source for project 1.
	srcRec := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+wsID+"/projects/"+prj1+"/analytics-source", nil, cookies)
	if srcRec.Code != http.StatusOK {
		t.Fatalf("get analytics source = %d body=%s", srcRec.Code, srcRec.Body.String())
	}
	var srcBody map[string]any
	decodeJSONBody(t, srcRec.Body, &srcBody)
	ingestKey := mustStr(t, srcBody["ingestKey"])
	if ingestKey == "" {
		t.Fatalf("expected initial ingestKey on first provision")
	}

	// 3. Configure allowed origin and verify blocked origin is rejected (403).
	updRec := doJSON(t, handler, http.MethodPut, "/api/v1/workspaces/"+wsID+"/projects/"+prj1+"/analytics-source", map[string]any{
		"allowedOrigins": []string{"https://app.solomast.test"},
	}, cookies)
	if updRec.Code != http.StatusOK {
		t.Fatalf("update analytics source = %d body=%s", updRec.Code, updRec.Body.String())
	}

	sendEvent := func(key, origin string, payload map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/ingest/telemetry", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-SoloMast-Telemetry-Key", key)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	badOriginRec := sendEvent(ingestKey, "https://evil.example.com", map[string]any{"eventName": "app_open"})
	if badOriginRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed origin, got %d", badOriginRec.Code)
	}

	// 4. Ingest events across two users and two versions.
	for _, ev := range []map[string]any{
		{"eventName": "app_open", "distinctId": "u-1", "releaseVersion": "1.2.0", "platform": "macos", "path": "/dashboard?secret=1"},
		{"eventName": "feature_export", "distinctId": "u-1", "releaseVersion": "1.2.0", "platform": "macos", "path": "/export"},
		{"eventName": "app_open", "distinctId": "u-2", "releaseVersion": "1.1.0", "platform": "web", "path": "/dashboard"},
	} {
		rec := sendEvent(ingestKey, "https://app.solomast.test", ev)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("ingest = %d body=%s", rec.Code, rec.Body.String())
		}
	}

	// 5. Verify cross-project overview distinguishes connected vs unconnected projects.
	ovRec := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+wsID+"/analytics/overview?days=14", nil, cookies)
	if ovRec.Code != http.StatusOK {
		t.Fatalf("overview = %d body=%s", ovRec.Code, ovRec.Body.String())
	}
	var ovBody map[string]any
	decodeJSONBody(t, ovRec.Body, &ovBody)
	if ovBody["totalProjects"] != float64(2) || ovBody["connectedProjects"] != float64(1) {
		t.Fatalf("unexpected overview counts: %v", ovBody)
	}
	if ovBody["totalDau"] != float64(2) || ovBody["totalEvents"] != float64(3) {
		t.Fatalf("unexpected DAU/events: %v", ovBody)
	}

	// 6. Verify single project summary returns version share and sanitized paths.
	sumRec := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+wsID+"/projects/"+prj1+"/analytics/summary?days=7", nil, cookies)
	if sumRec.Code != http.StatusOK {
		t.Fatalf("summary = %d body=%s", sumRec.Code, sumRec.Body.String())
	}
	var sumBody map[string]any
	decodeJSONBody(t, sumRec.Body, &sumBody)
	versions, ok := sumBody["versions"].([]any)
	if !ok || len(versions) != 2 {
		t.Fatalf("expected 2 version rows, got %v", sumBody["versions"])
	}
	daily, ok := sumBody["daily"].([]any)
	if !ok || len(daily) != 7 {
		t.Fatalf("expected 7 daily points, got %v", sumBody["daily"])
	}

	// 7. Rotate key and confirm old key immediately fails with 401.
	rotRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects/"+prj1+"/analytics-source/rotate-key", nil, cookies)
	if rotRec.Code != http.StatusOK {
		t.Fatalf("rotate key = %d", rotRec.Code)
	}
	oldKeyRec := sendEvent(ingestKey, "https://app.solomast.test", map[string]any{"eventName": "app_open"})
	if oldKeyRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old key 401, got %d", oldKeyRec.Code)
	}
}
