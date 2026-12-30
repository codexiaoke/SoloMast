package httpapi_test

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/harness"
	harnesspg "solomast/internal/harness/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/system"
	systempg "solomast/internal/system/pgstore"
)

func TestHTTPM1BSecretsModelsTasksAndSSE(t *testing.T) {
	t.Parallel()

	pool := pgdb.OpenTestPool(t)
	clk := clock.Fixed{Current: time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)}
	cipher, err := crypto.DeriveEnvelopeCipher("http-m1b-e2e-master-key-2026")
	if err != nil {
		t.Fatalf("DeriveEnvelopeCipher: %v", err)
	}

	sseBroker := httpapi.NewSSEBroker()
	accessSvc, err := access.New(accesspg.New(pool), access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("access.New: %v", err)
	}
	systemSvc, err := system.New(systempg.New(pool), accessSvc, clk, system.WithEventSink(sseBroker))
	if err != nil {
		t.Fatalf("system.New: %v", err)
	}
	harnessSvc, err := harness.New(harnesspg.New(pool), accessSvc, accessSvc, clk)
	if err != nil {
		t.Fatalf("harness.New: %v", err)
	}

	srv := httpapi.NewServer(httpapi.Deps{
		Version: "0.1.0-test",
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:      pool,
		Clock:   clk,
		Access:  accessSvc,
		System:  systemSvc,
		Harness: harnessSvc,
		SSE:     sseBroker,
	})

	bootRec := doJSON(t, srv, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{
		"username": "m1badmin",
		"password": "m1b-admin-password-2026!",
	}, nil)
	if bootRec.Code != http.StatusCreated {
		t.Fatalf("bootstrap status = %d; body=%s", bootRec.Code, bootRec.Body.String())
	}
	var bootResp generated.BootstrapResponse
	decodeJSON(t, bootRec.Body.Bytes(), &bootResp)
	wsID := bootResp.DefaultWorkspace.Id
	cookies := []*http.Cookie{findCookie(bootRec.Result().Cookies(), httpapi.SessionCookieName)}

	// 1. Store an API key secret; verify ciphertext at rest and zero plaintext in HTTP/audit.
	rawAPIKey := "sk-live-solomast-topsecret-9876"
	secRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/secrets", map[string]any{
		"name":        "OpenAI Personal Key",
		"scope":       "personal",
		"kind":        "llm_api_key",
		"description": "Primary key for research",
		"value":       rawAPIKey,
	}, cookies)
	if secRec.Code != http.StatusCreated {
		t.Fatalf("create secret status = %d; body=%s", secRec.Code, secRec.Body.String())
	}
	if strings.Contains(secRec.Body.String(), rawAPIKey) {
		t.Fatalf("create secret response leaked plaintext API key")
	}
	var secSummary generated.SecretSummary
	decodeJSON(t, secRec.Body.Bytes(), &secSummary)
	if secSummary.Hint != "sk-...9876" {
		t.Fatalf("unexpected secret hint %q", secSummary.Hint)
	}

	var storedCipher string
	if err := pool.QueryRow(t.Context(), `SELECT ciphertext FROM access.secrets WHERE id = $1`, secSummary.Id).Scan(&storedCipher); err != nil {
		t.Fatalf("query secrets.ciphertext: %v", err)
	}
	if !strings.HasPrefix(storedCipher, "v1:") || strings.Contains(storedCipher, rawAPIKey) {
		t.Fatalf("secret must be AEAD encrypted at rest, got %q", storedCipher)
	}

	// List secrets must never expose plaintext.
	secListRec := doJSON(t, srv, http.MethodGet, "/api/v1/workspaces/"+wsID+"/secrets", nil, cookies)
	if secListRec.Code != http.StatusOK || strings.Contains(secListRec.Body.String(), rawAPIKey) {
		t.Fatalf("list secrets status=%d leaked=%v", secListRec.Code, strings.Contains(secListRec.Body.String(), rawAPIKey))
	}

	// Verify audit_logs never recorded plaintext API key.
	var leakedAudits int
	if err := pool.QueryRow(t.Context(), `SELECT COUNT(*) FROM access.audit_logs WHERE details::text LIKE $1`, "%"+rawAPIKey+"%").Scan(&leakedAudits); err != nil {
		t.Fatalf("query audit_logs: %v", err)
	}
	if leakedAudits != 0 {
		t.Fatalf("audit_logs leaked plaintext secret (%d rows)", leakedAudits)
	}

	// 2. Register an AI model referencing the secret by secretId; deleting the secret must return 409 SECRET_IN_USE.
	modelRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/models", map[string]any{
		"name":               "GPT-4.1 mini",
		"provider":           "openai_compatible",
		"modelName":          "gpt-4.1-mini",
		"accessMode":         "personal",
		"secretId":           secSummary.Id,
		"inputCostPer1mUsd":  0.4,
		"outputCostPer1mUsd": 1.6,
		"costKnown":          true,
		"monthlyBudgetUsd":   10.0,
	}, cookies)
	if modelRec.Code != http.StatusCreated {
		t.Fatalf("create model status = %d; body=%s", modelRec.Code, modelRec.Body.String())
	}
	var modelDTO generated.AIModel
	decodeJSON(t, modelRec.Body.Bytes(), &modelDTO)

	delInUseRec := doJSON(t, srv, http.MethodDelete, "/api/v1/workspaces/"+wsID+"/secrets/"+secSummary.Id, nil, cookies)
	if delInUseRec.Code != http.StatusConflict {
		t.Fatalf("deleting in-use secret status = %d, want 409; body=%s", delInUseRec.Code, delInUseRec.Body.String())
	}

	// Record usage and query /models/usage.
	if _, err := harnessSvc.RecordUsage(t.Context(), harness.RecordUsageInput{
		WorkspaceID:  id.WorkspaceID(wsID),
		ModelID:      id.ModelID(modelDTO.Id),
		ActorID:      id.UserID(bootResp.User.Id),
		InputTokens:  100_000,
		OutputTokens: 50_000,
	}); err != nil {
		t.Fatalf("RecordUsage: %v", err)
	}
	usageRec := doJSON(t, srv, http.MethodGet, "/api/v1/workspaces/"+wsID+"/models/usage", nil, cookies)
	if usageRec.Code != http.StatusOK {
		t.Fatalf("GET /models/usage status = %d; body=%s", usageRec.Code, usageRec.Body.String())
	}
	var usageResp generated.AIUsageSummaryResponse
	decodeJSON(t, usageRec.Body.Bytes(), &usageResp)
	if usageResp.TotalRequests != 1 || usageResp.TotalTokens != 150_000 || usageResp.EstimatedCostUsd == nil {
		t.Fatalf("unexpected usage summary: %+v", usageResp)
	}

	// 3. Enqueue a background task, list it, subscribe to SSE, update progress, and cancel via HTTP.
	task, err := systemSvc.EnqueueTask(t.Context(), system.EnqueueTaskInput{
		ActorID:     id.UserID(bootResp.User.Id),
		WorkspaceID: id.WorkspaceID(wsID),
		Kind:        "research",
		Queue:       "research",
		Title:       "Market scan",
	})
	if err != nil {
		t.Fatalf("EnqueueTask: %v", err)
	}

	taskListRec := doJSON(t, srv, http.MethodGet, "/api/v1/workspaces/"+wsID+"/tasks?kind=research", nil, cookies)
	if taskListRec.Code != http.StatusOK {
		t.Fatalf("GET /tasks status = %d; body=%s", taskListRec.Code, taskListRec.Body.String())
	}
	var taskList generated.BackgroundTaskListResponse
	decodeJSON(t, taskListRec.Body.Bytes(), &taskList)
	if taskList.Total != 1 || taskList.Items[0].Id != task.ID.String() {
		t.Fatalf("unexpected tasks list: %+v", taskList)
	}

	// Verify real-time SSE stream receives task.progress event for authorized subscriber.
	ts := httptest.NewServer(srv)
	defer ts.Close()

	sseCtx, cancelSSE := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancelSSE()
	sseReq, err := http.NewRequestWithContext(sseCtx, http.MethodGet, ts.URL+"/api/v1/events/stream?workspaceId="+wsID, nil)
	if err != nil {
		t.Fatalf("NewRequestWithContext SSE: %v", err)
	}
	sseReq.AddCookie(cookies[0])

	sseResp, err := ts.Client().Do(sseReq)
	if err != nil {
		t.Fatalf("SSE connect: %v", err)
	}
	defer func() { _ = sseResp.Body.Close() }()
	if sseResp.StatusCode != http.StatusOK {
		t.Fatalf("SSE status = %d, want 200", sseResp.StatusCode)
	}

	reader := bufio.NewReader(sseResp.Body)
	firstLine, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(firstLine, "event: ready") {
		t.Fatalf("expected SSE ready event, got %q (err=%v)", firstLine, err)
	}
	_, _ = reader.ReadString('\n') // data line
	_, _ = reader.ReadString('\n') // blank line

	pct := int16(42)
	if _, err := systemSvc.UpdateTaskProgress(t.Context(), id.WorkspaceID(wsID), task.ID, "fetching sources", &pct); err != nil {
		t.Fatalf("UpdateTaskProgress: %v", err)
	}
	evLine, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(evLine, "event: task.progress") {
		t.Fatalf("expected SSE task.progress event, got %q (err=%v)", evLine, err)
	}
	dataLine, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(dataLine, `"progress":42`) || !strings.Contains(dataLine, task.ID.String()) {
		t.Fatalf("unexpected SSE task.progress payload %q (err=%v)", dataLine, err)
	}
	cancelSSE()

	// Cancel task via HTTP endpoint.
	cancelRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/tasks/"+task.ID.String()+"/cancel", nil, cookies)
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("POST /tasks/{id}/cancel status = %d; body=%s", cancelRec.Code, cancelRec.Body.String())
	}
	var canceledDTO generated.BackgroundTask
	decodeJSON(t, cancelRec.Body.Bytes(), &canceledDTO)
	if canceledDTO.Status != generated.BackgroundTaskStatusCanceled {
		t.Fatalf("canceled task status = %q, want canceled", canceledDTO.Status)
	}
}
