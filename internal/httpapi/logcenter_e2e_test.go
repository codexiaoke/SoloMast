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
	"solomast/internal/httpapi"
	"solomast/internal/logcenter"
	logcenterpg "solomast/internal/logcenter/pgstore"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/pgdb"
	"solomast/internal/projects"
	projectspg "solomast/internal/projects/pgstore"
)

func TestLogCenterBatchIngestRedactionAndSearchE2E(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	clk := clock.Real()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	cipher, err := crypto.DeriveEnvelopeCipher("solomast-logcenter-e2e-master-key-1234567890")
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
	logSvc, err := logcenter.New(logcenterpg.New(pool), accessSvc, clk)
	if err != nil {
		t.Fatalf("logcenter svc: %v", err)
	}

	handler := httpapi.NewServer(httpapi.Deps{
		Version:   "test",
		Logger:    logger,
		Access:    accessSvc,
		Projects:  projectsSvc,
		LogCenter: logSvc,
		Clock:     clk,
		DB:        pool,
	})

	// 1. Bootstrap + create project.
	bootRec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{
		"username":      "logowner",
		"password":      "LogCenterPass123!",
		"workspaceName": "日志空间",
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

	prjRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects", map[string]any{"name": "核心网关"}, cookies)
	var prjBody map[string]any
	decodeJSONBody(t, prjRec.Body, &prjBody)
	prjID := mustStr(t, prjBody["id"])

	// 2. Provision log source key.
	srcRec := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+wsID+"/projects/"+prjID+"/log-source", nil, cookies)
	if srcRec.Code != http.StatusOK {
		t.Fatalf("get log source = %d body=%s", srcRec.Code, srcRec.Body.String())
	}
	var srcBody map[string]any
	decodeJSONBody(t, srcRec.Body, &srcBody)
	logKey := mustStr(t, srcBody["ingestKey"])

	// 3. Ingest a batch containing a plaintext DB DSN and API key -> verify server-side redaction.
	sendBatch := func(key string, entries []map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(map[string]any{"entries": entries})
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/ingest/logs", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-SoloMast-Log-Key", key)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	ingRec := sendBatch(logKey, []map[string]any{
		{
			"environment":    "production",
			"service":        "api-gateway",
			"level":          "error",
			"message":        "upstream timeout postgres://root:UltraSecret88@pg.internal:5432/prod",
			"traceId":        "trc_alpha_99",
			"releaseVersion": "2.1.0",
			"attrs":          map[string]any{"api_key": "sk-secretkey999999", "latencyMs": 482},
		},
		{
			"environment": "staging",
			"service":     "worker",
			"level":       "info",
			"message":     "job completed cleanly",
			"traceId":     "trc_beta_11",
		},
	})
	if ingRec.Code != http.StatusAccepted {
		t.Fatalf("ingest logs = %d body=%s", ingRec.Code, ingRec.Body.String())
	}
	var ingBody map[string]any
	decodeJSONBody(t, ingRec.Body, &ingBody)
	if ingBody["accepted"] != float64(2) || ingBody["redacted"] != float64(1) {
		t.Fatalf("unexpected ingest summary: %v", ingBody)
	}

	// 4. Query by traceId and verify secret is completely stripped.
	qRec := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+wsID+"/logs?traceId=trc_alpha_99&level=error", nil, cookies)
	if qRec.Code != http.StatusOK {
		t.Fatalf("query logs = %d body=%s", qRec.Code, qRec.Body.String())
	}
	rawJSON := qRec.Body.String()
	if strings.Contains(rawJSON, "UltraSecret88") || strings.Contains(rawJSON, "sk-secretkey999999") {
		t.Fatalf("secret leaked in log query response: %s", rawJSON)
	}
	var qBody map[string]any
	decodeJSONBody(t, strings.NewReader(rawJSON), &qBody)
	items, ok := qBody["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("expected 1 matched log entry, got %v", qBody["items"])
	}

	// 5. Rotate key and verify old key returns 401.
	rotRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects/"+prjID+"/log-source/rotate-key", nil, cookies)
	if rotRec.Code != http.StatusOK {
		t.Fatalf("rotate log key = %d", rotRec.Code)
	}
	oldRec := sendBatch(logKey, []map[string]any{{"message": "should fail"}})
	if oldRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old key 401, got %d", oldRec.Code)
	}
}
