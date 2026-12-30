package httpapi_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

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
	"solomast/internal/projects"
	projectspg "solomast/internal/projects/pgstore"
	"solomast/internal/system"
	systempg "solomast/internal/system/pgstore"
	"solomast/internal/worker"
)

type stubProjectsHarnessAdapter struct {
	svc *projects.Service
}

func (a *stubProjectsHarnessAdapter) ReadIdeaForHarness(
	ctx context.Context,
	actorID id.UserID,
	workspaceID id.WorkspaceID,
	ideaID id.IdeaID,
) (harness.IdeaSnapshot, error) {
	idea, err := a.svc.GetIdea(ctx, actorID, workspaceID, ideaID)
	if err != nil {
		return harness.IdeaSnapshot{}, err
	}
	return harness.IdeaSnapshot{
		ID:       idea.ID,
		Title:    idea.Title,
		Summary:  idea.Summary,
		Category: idea.Category,
		Tags:     idea.Tags,
		Status:   string(idea.Status),
	}, nil
}

func (a *stubProjectsHarnessAdapter) ReadProjectForHarness(
	ctx context.Context,
	actorID id.UserID,
	workspaceID id.WorkspaceID,
	projectID id.ProjectID,
) (harness.ProjectSnapshot, error) {
	prj, err := a.svc.GetProject(ctx, actorID, workspaceID, projectID)
	if err != nil {
		return harness.ProjectSnapshot{}, err
	}
	return harness.ProjectSnapshot{
		ID:      prj.ID,
		Name:    prj.Name,
		Slug:    prj.Slug,
		Summary: prj.Summary,
		Stage:   string(prj.Stage),
		RepoURL: prj.RepoURL,
	}, nil
}

type stubResearchQueueAdapter struct {
	svc *system.Service
}

func (a *stubResearchQueueAdapter) EnqueueResearchTask(
	ctx context.Context,
	req harness.EnqueueResearchTaskRequest,
) (harness.QueuedResearchTask, error) {
	task, err := a.svc.EnqueueTask(ctx, system.EnqueueTaskInput{
		ActorID:      req.ActorID,
		WorkspaceID:  req.WorkspaceID,
		Kind:         worker.KindResearch,
		Queue:        worker.QueueResearch,
		Title:        req.Title,
		CurrentStep:  "queued for research",
		ResourceType: "idea",
		ResourceID:   req.IdeaID.String(),
		IdeaID:       req.IdeaID,
		Payload:      req.Payload,
	})
	if err != nil {
		return harness.QueuedResearchTask{}, err
	}
	return harness.QueuedResearchTask{
		TaskID:      task.ID,
		OperationID: task.OperationID,
	}, nil
}

func (a *stubResearchQueueAdapter) UpdateResearchProgress(
	ctx context.Context,
	workspaceID id.WorkspaceID,
	taskID id.TaskID,
	step string,
	progress *int16,
) error {
	_, err := a.svc.UpdateTaskProgress(ctx, workspaceID, taskID, step, progress)
	return err
}

type stubWebSearcher struct{}

func (stubWebSearcher) Search(_ context.Context, query string, _ int) ([]harness.ResearchSource, error) {
	return []harness.ResearchSource{
		{
			Title:   "Self-Hosted Agent Benchmarks",
			URL:     "https://docs.example.test/agent-benchmarks",
			Snippet: "Benchmark comparison for " + query,
		},
	}, nil
}

func TestHTTPHarnessResearchCarryOverModelSwitchAndRevocationE2E(t *testing.T) {
	t.Parallel()

	pool := pgdb.OpenTestPool(t)
	clk := clock.Fixed{Current: time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC)}
	cipher, err := crypto.DeriveEnvelopeCipher("http-harness-e2e-master-key-2026")
	if err != nil {
		t.Fatalf("DeriveEnvelopeCipher: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	rawAPIKey := "sk-live-harness-e2e-secret-4242"

	// Local stub OpenAI-compatible SSE server verifying auth header, tool loop, and model switching.
	var (
		llmMu             sync.Mutex
		llmSeenModels     []string
		llmSeenAuthHeader atomic.Bool
		circuitBreakMode  atomic.Bool
	)
	stubLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer "+rawAPIKey {
			llmSeenAuthHeader.Store(true)
		}
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/models") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"stub-research-v1"}]}`))
			return
		}
		var req struct {
			Model    string `json:"model"`
			Messages []struct {
				Role     string `json:"role"`
				Content  string `json:"content"`
				ToolName string `json:"name"`
			} `json:"messages"`
		}
		if decErr := json.NewDecoder(r.Body).Decode(&req); decErr != nil {
			http.Error(w, decErr.Error(), http.StatusBadRequest)
			return
		}

		llmMu.Lock()
		llmSeenModels = append(llmSeenModels, req.Model)
		llmMu.Unlock()

		var toolTurns int
		var sawIdeaID string
		for _, m := range req.Messages {
			if m.Role == "tool" {
				toolTurns++
			}
			if m.Role == "system" && strings.Contains(m.Content, "Context ideaId: ") {
				for line := range strings.SplitSeq(m.Content, "\n") {
					if after, ok := strings.CutPrefix(line, "Context ideaId: "); ok {
						sawIdeaID = strings.TrimSpace(after)
					}
				}
			}
		}

		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)

		writeChunk := func(payload string) {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
			if flusher != nil {
				flusher.Flush()
			}
		}

		if circuitBreakMode.Load() {
			// Emit partial analysis plus a web_search call so maxSteps=1 triggers step_limit preservation.
			writeChunk(`{"choices":[{"delta":{"content":"Partial deep-dive findings before hitting step limit."},"finish_reason":null}]}`)
			writeChunk(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"cb_1","type":"function","function":{"name":"web_search","arguments":"{\"query\":\"solomast circuit breaker test\"}"}}]},"finish_reason":"tool_calls"}]}`)
			writeChunk(`{"choices":[],"usage":{"prompt_tokens":120,"completion_tokens":45}}`)
			writeChunk(`[DONE]`)
			return
		}

		// Research mode runs a 3-step tool sequence: read_idea -> web_search -> save_research_report -> final summary.
		isResearch := false
		for _, m := range req.Messages {
			if m.Role == "system" && strings.Contains(m.Content, "background research task") {
				isResearch = true
				break
			}
		}

		if isResearch {
			switch toolTurns {
			case 0:
				argsJSON, _ := json.Marshal(map[string]string{"ideaId": sawIdeaID})
				chunk, _ := json.Marshal(map[string]any{
					"choices": []map[string]any{{
						"delta": map[string]any{
							"content": "Inspecting idea context... ",
							"tool_calls": []map[string]any{{
								"index": 0,
								"id":    "call_idea",
								"type":  "function",
								"function": map[string]any{
									"name":      "read_idea",
									"arguments": string(argsJSON),
								},
							}},
						},
						"finish_reason": "tool_calls",
					}},
				})
				writeChunk(string(chunk))
				writeChunk(`{"choices":[],"usage":{"prompt_tokens":100,"completion_tokens":30}}`)
				writeChunk(`[DONE]`)
				return
			case 1:
				writeChunk(`{"choices":[{"delta":{"content":"Searching public sources... ","tool_calls":[{"index":0,"id":"call_search","type":"function","function":{"name":"web_search","arguments":"{\"query\":\"self-hosted developer workbench\"}"}}]},"finish_reason":"tool_calls"}]}`)
				writeChunk(`{"choices":[],"usage":{"prompt_tokens":140,"completion_tokens":35}}`)
				writeChunk(`[DONE]`)
				return
			case 2:
				reportArgs, _ := json.Marshal(map[string]any{
					"summary":       "High feasibility for a Go + PostgreSQL self-hosted workbench.",
					"markdownBody":  "# Feasibility Report\n\nStrong market fit with cited [Self-Hosted Agent Benchmarks](https://docs.example.test/agent-benchmarks).",
					"openQuestions": []string{"Should v1.1 add multi-region worker federation?"},
					"sources": []map[string]string{{
						"title":   "Self-Hosted Agent Benchmarks",
						"url":     "https://docs.example.test/agent-benchmarks",
						"snippet": "Verified public benchmark",
					}},
				})
				chunk, _ := json.Marshal(map[string]any{
					"choices": []map[string]any{{
						"delta": map[string]any{
							"tool_calls": []map[string]any{{
								"index": 0,
								"id":    "call_save",
								"type":  "function",
								"function": map[string]any{
									"name":      "save_research_report",
									"arguments": string(reportArgs),
								},
							}},
						},
						"finish_reason": "tool_calls",
					}},
				})
				writeChunk(string(chunk))
				writeChunk(`{"choices":[],"usage":{"prompt_tokens":180,"completion_tokens":90}}`)
				writeChunk(`[DONE]`)
				return
			default:
				writeChunk(`{"choices":[{"delta":{"content":"Research report saved with citations."},"finish_reason":"stop"}]}`)
				writeChunk(`{"choices":[],"usage":{"prompt_tokens":200,"completion_tokens":25}}`)
				writeChunk(`[DONE]`)
				return
			}
		}

		// Interactive chat turn echoes active model name.
		replyChunk, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{{
				"delta":         map[string]any{"content": "Interactive answer from " + req.Model},
				"finish_reason": "stop",
			}},
		})
		writeChunk(string(replyChunk))
		writeChunk(`{"choices":[],"usage":{"prompt_tokens":90,"completion_tokens":20}}`)
		writeChunk(`[DONE]`)
	}))
	defer stubLLM.Close()

	// Wire full panel composition: River worker + access + system + projects + harness + SSE.
	sseBroker := httpapi.NewSSEBroker()
	bgWorker, err := worker.New(worker.Config{
		Pool:            pool,
		Logger:          logger,
		ResearchWorkers: 2,
	})
	if err != nil {
		t.Fatalf("worker.New: %v", err)
	}

	accessStore := accesspg.New(pool)
	accessSvc, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("access.New: %v", err)
	}

	systemStore := systempg.New(pool, bgWorker.EnqueueTaskJobTx)
	systemSvc, err := system.New(systemStore, accessSvc, clk, system.WithJobCanceler(bgWorker), system.WithEventSink(sseBroker))
	if err != nil {
		t.Fatalf("system.New: %v", err)
	}
	bgWorker.BindSystemService(systemSvc)

	harnessStore := harnesspg.New(pool)
	projectsStore := projectspg.New(pool, projectspg.TxHooks{
		OnTimeline: func(txCtx context.Context, tx pgx.Tx, rec projects.TimelineRecord) error {
			return systemStore.InsertTimelineEventTx(txCtx, tx, system.TimelineEvent{
				ID:           rec.ID,
				WorkspaceID:  rec.WorkspaceID,
				OperationID:  rec.OperationID,
				EventType:    rec.EventType,
				ActorID:      rec.ActorID,
				ProjectID:    rec.ProjectID,
				ResourceType: rec.ResourceType,
				ResourceID:   rec.ResourceID,
				Summary:      rec.Summary,
				Metadata:     rec.Metadata,
				OccurredAt:   rec.OccurredAt,
				ReceivedAt:   clk.Now().UTC(),
			})
		},
		OnAudit: func(txCtx context.Context, tx pgx.Tx, rec projects.AuditRecord) error {
			return accessStore.InsertAuditLogTx(txCtx, tx, access.AuditEntry{
				ID:          rec.ID,
				WorkspaceID: rec.WorkspaceID,
				OperationID: rec.OperationID,
				ActorID:     rec.ActorID,
				Action:      rec.Action,
				TargetType:  rec.TargetType,
				TargetID:    rec.TargetID,
				Result:      access.AuditResult(rec.Result),
				IPAddr:      rec.IPAddr,
				Details:     rec.Details,
			})
		},
		LoadIdeaResearch: func(txCtx context.Context, tx pgx.Tx, workspaceID id.WorkspaceID, ideaID id.IdeaID) ([]projects.ResearchCarryOver, error) {
			reports, rErr := harnessStore.ListIdeaResearchReportsTx(txCtx, tx, workspaceID, ideaID)
			if rErr != nil {
				return nil, rErr
			}
			out := make([]projects.ResearchCarryOver, 0, len(reports))
			for _, rpt := range reports {
				out = append(out, projects.ResearchCarryOver{
					ReportID:     rpt.ID.String(),
					Topic:        rpt.Topic,
					Summary:      rpt.Summary,
					MarkdownBody: rpt.MarkdownBody,
					StopReason:   string(rpt.StopReason),
					SourceCount:  len(rpt.Sources),
				})
			}
			return out, nil
		},
	})
	projectsSvc, err := projects.New(projectsStore, accessSvc, clk)
	if err != nil {
		t.Fatalf("projects.New: %v", err)
	}

	harnessSvc, err := harness.New(
		harnessStore,
		accessSvc,
		accessSvc,
		clk,
		harness.WithIdeaReader(&stubProjectsHarnessAdapter{svc: projectsSvc}),
		harness.WithProjectReader(&stubProjectsHarnessAdapter{svc: projectsSvc}),
		harness.WithWebSearcher(stubWebSearcher{}),
		harness.WithResearchTaskQueue(&stubResearchQueueAdapter{svc: systemSvc}),
		harness.WithStreamSink(sseBroker),
	)
	if err != nil {
		t.Fatalf("harness.New: %v", err)
	}
	bgWorker.BindResearchHandler(func(jobCtx context.Context, task system.BackgroundTask) (map[string]any, error) {
		payload, pErr := harness.ParseResearchJobPayload(task.WorkspaceID, task.ActorID, task.ID, task.OperationID, task.Payload)
		if pErr != nil {
			return nil, pErr
		}
		return harnessSvc.ExecuteResearchJob(jobCtx, payload)
	})

	workerCtx, stopWorker := context.WithCancel(t.Context())
	workerDone := make(chan error, 1)
	go func() {
		workerDone <- bgWorker.Start(workerCtx)
	}()
	t.Cleanup(func() {
		stopWorker()
		if wErr := <-workerDone; wErr != nil {
			t.Errorf("worker shutdown error: %v", wErr)
		}
	})

	srv := httpapi.NewServer(httpapi.Deps{
		Version:  "0.1.0-test",
		Logger:   logger,
		DB:       pool,
		Clock:    clk,
		Access:   accessSvc,
		Projects: projectsSvc,
		System:   systemSvc,
		Harness:  harnessSvc,
		SSE:      sseBroker,
	})

	// 1. Bootstrap admin, store encrypted LLM API key, create 2 models pointing to stub LLM, and create an idea.
	bootRec := doJSON(t, srv, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{
		"username": "harnessadmin",
		"password": "harness-e2e-password-2026!",
	}, nil)
	if bootRec.Code != http.StatusCreated {
		t.Fatalf("bootstrap status = %d; body=%s", bootRec.Code, bootRec.Body.String())
	}
	var bootResp generated.BootstrapResponse
	decodeJSON(t, bootRec.Body.Bytes(), &bootResp)
	wsID := bootResp.DefaultWorkspace.Id
	userID := bootResp.User.Id
	cookies := []*http.Cookie{findCookie(bootRec.Result().Cookies(), httpapi.SessionCookieName)}

	secRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/secrets", map[string]any{
		"name":  "Stub LLM Key",
		"scope": "personal",
		"kind":  "llm_api_key",
		"value": rawAPIKey,
	}, cookies)
	if secRec.Code != http.StatusCreated {
		t.Fatalf("create secret status = %d; body=%s", secRec.Code, secRec.Body.String())
	}
	var secDTO generated.SecretSummary
	decodeJSON(t, secRec.Body.Bytes(), &secDTO)

	model1Rec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/models", map[string]any{
		"name":               "Primary Research Model",
		"provider":           "openai_compatible",
		"modelName":          "stub-research-v1",
		"baseUrl":            stubLLM.URL,
		"accessMode":         "personal",
		"secretId":           secDTO.Id,
		"inputCostPer1mUsd":  1.0,
		"outputCostPer1mUsd": 2.0,
		"costKnown":          true,
	}, cookies)
	if model1Rec.Code != http.StatusCreated {
		t.Fatalf("create model1 status = %d; body=%s", model1Rec.Code, model1Rec.Body.String())
	}
	var model1DTO generated.AIModel
	decodeJSON(t, model1Rec.Body.Bytes(), &model1DTO)

	// Verify real connectivity probe returns ok=true with measured latency.
	probeRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/models/"+model1DTO.Id+"/probe", nil, cookies)
	if probeRec.Code != http.StatusOK {
		t.Fatalf("POST /models/{id}/probe status = %d; body=%s", probeRec.Code, probeRec.Body.String())
	}
	var probeResp generated.ProbeAIModelResponse
	decodeJSON(t, probeRec.Body.Bytes(), &probeResp)
	if !probeResp.Ok || probeResp.StatusCode != http.StatusOK || probeResp.LatencyMs <= 0 {
		t.Fatalf("unexpected probe response: %+v", probeResp)
	}

	model2Rec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/models", map[string]any{
		"name":       "Secondary Chat Model",
		"provider":   "openai_compatible",
		"modelName":  "stub-chat-v2",
		"baseUrl":    stubLLM.URL,
		"accessMode": "personal",
		"secretId":   secDTO.Id,
	}, cookies)
	if model2Rec.Code != http.StatusCreated {
		t.Fatalf("create model2 status = %d; body=%s", model2Rec.Code, model2Rec.Body.String())
	}
	var model2DTO generated.AIModel
	decodeJSON(t, model2Rec.Body.Bytes(), &model2DTO)

	ideaRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/ideas", map[string]any{
		"title":    "SoloMast Agent Workbench",
		"summary":  "Self-hosted project and agent control plane",
		"category": "devtools",
		"tags":     []string{"go", "postgres"},
	}, cookies)
	if ideaRec.Code != http.StatusCreated {
		t.Fatalf("create idea status = %d; body=%s", ideaRec.Code, ideaRec.Body.String())
	}
	var ideaDTO generated.Idea
	decodeJSON(t, ideaRec.Body.Bytes(), &ideaDTO)

	// Open SSE stream to confirm harness.delta and task.progress broadcast during background research.
	ts := httptest.NewServer(srv)
	defer ts.Close()
	sseCtx, cancelSSE := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancelSSE()
	sseReq, err := http.NewRequestWithContext(sseCtx, http.MethodGet, ts.URL+"/api/v1/events/stream?workspaceId="+wsID, nil)
	if err != nil {
		t.Fatalf("new SSE req: %v", err)
	}
	sseReq.AddCookie(cookies[0])
	sseResp, err := ts.Client().Do(sseReq)
	if err != nil {
		t.Fatalf("SSE connect: %v", err)
	}
	defer func() { _ = sseResp.Body.Close() }()

	var (
		sseSawDelta atomic.Bool
		sseDone     = make(chan struct{})
	)
	go func() {
		defer close(sseDone)
		scanner := bufio.NewScanner(sseResp.Body)
		for scanner.Scan() {
			if strings.Contains(scanner.Text(), "event: harness.delta") {
				sseSawDelta.Store(true)
			}
		}
	}()

	// 2. Launch background idea research -> 202 Accepted.
	startRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/ideas/"+ideaDTO.Id+"/research", map[string]any{
		"modelId":  model1DTO.Id,
		"mode":     "comprehensive",
		"topic":    "Market & Architecture Feasibility",
		"question": "Assess feasibility and cite public benchmarks",
	}, cookies)
	if startRec.Code != http.StatusAccepted {
		t.Fatalf("POST /research status = %d, want 202; body=%s", startRec.Code, startRec.Body.String())
	}
	var accepted generated.StartIdeaResearchResponse
	decodeJSON(t, startRec.Body.Bytes(), &accepted)
	if accepted.TaskId == "" || accepted.SessionId == "" || !strings.Contains(accepted.StatusUrl, accepted.TaskId) {
		t.Fatalf("unexpected 202 payload: %+v", accepted)
	}

	// Verify neither River jobs nor background_tasks contain plaintext API keys.
	var leakedPayloads int
	if err := pool.QueryRow(t.Context(), `
		SELECT (SELECT COUNT(*) FROM system.background_tasks WHERE payload::text LIKE $1)
		     + (SELECT COUNT(*) FROM river.river_job WHERE args::text LIKE $1)
	`, "%"+rawAPIKey+"%").Scan(&leakedPayloads); err != nil {
		t.Fatalf("check secret leakage in queue tables: %v", err)
	}
	if leakedPayloads != 0 {
		t.Fatalf("queue tables leaked plaintext API key (%d rows)", leakedPayloads)
	}

	// Poll task until River finishes background research.
	waitTaskSucceeded(t, srv, wsID, accepted.TaskId, cookies)
	cancelSSE()
	<-sseDone

	if !llmSeenAuthHeader.Load() {
		t.Fatalf("stub LLM never received decrypted Authorization Bearer header")
	}
	if !sseSawDelta.Load() {
		t.Fatalf("expected SSE stream to receive harness.delta events during research")
	}

	// Verify cited Markdown research report persisted and accessible via HTTP.
	reportsRec := doJSON(t, srv, http.MethodGet, "/api/v1/workspaces/"+wsID+"/ideas/"+ideaDTO.Id+"/research-reports", nil, cookies)
	if reportsRec.Code != http.StatusOK {
		t.Fatalf("GET /research-reports status = %d; body=%s", reportsRec.Code, reportsRec.Body.String())
	}
	var reportsList generated.IdeaResearchReportListResponse
	decodeJSON(t, reportsRec.Body.Bytes(), &reportsList)
	if len(reportsList.Items) != 1 {
		t.Fatalf("expected 1 saved research report, got %d", len(reportsList.Items))
	}
	rpt1 := reportsList.Items[0]
	if rpt1.StopReason != generated.ResearchStopReasonCompleted || len(rpt1.Sources) == 0 || !strings.Contains(rpt1.MarkdownBody, "https://docs.example.test/agent-benchmarks") {
		t.Fatalf("unexpected research report: %+v", rpt1)
	}

	// Fetch single report endpoint.
	oneRptRec := doJSON(t, srv, http.MethodGet, "/api/v1/workspaces/"+wsID+"/ideas/"+ideaDTO.Id+"/research-reports/"+rpt1.Id, nil, cookies)
	if oneRptRec.Code != http.StatusOK {
		t.Fatalf("GET /research-reports/{id} status = %d; body=%s", oneRptRec.Code, oneRptRec.Body.String())
	}

	// 3. Second research run with maxSteps=1 triggers circuit breaker and saves a partial report.
	circuitBreakMode.Store(true)
	startCBRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/ideas/"+ideaDTO.Id+"/research", map[string]any{
		"modelId":   model1DTO.Id,
		"sessionId": accepted.SessionId,
		"mode":      "focused",
		"topic":     "Deep Cost Check",
		"question":  "Check enterprise cost bounds",
		"maxSteps":  1,
	}, cookies)
	if startCBRec.Code != http.StatusAccepted {
		t.Fatalf("POST /research #2 status = %d; body=%s", startCBRec.Code, startCBRec.Body.String())
	}
	var acceptedCB generated.StartIdeaResearchResponse
	decodeJSON(t, startCBRec.Body.Bytes(), &acceptedCB)
	waitTaskSucceeded(t, srv, wsID, acceptedCB.TaskId, cookies)
	circuitBreakMode.Store(false)

	reportsRec2 := doJSON(t, srv, http.MethodGet, "/api/v1/workspaces/"+wsID+"/ideas/"+ideaDTO.Id+"/research-reports", nil, cookies)
	var reportsList2 generated.IdeaResearchReportListResponse
	decodeJSON(t, reportsRec2.Body.Bytes(), &reportsList2)
	if len(reportsList2.Items) != 2 {
		t.Fatalf("expected 2 research reports after circuit-breaker run, got %d", len(reportsList2.Items))
	}
	var sawStepLimitReport bool
	for _, r := range reportsList2.Items {
		if r.StopReason == generated.ResearchStopReasonStepLimit && strings.Contains(r.MarkdownBody, "Partial conclusion") && len(r.Sources) > 0 {
			sawStepLimitReport = true
		}
	}
	if !sawStepLimitReport {
		t.Fatalf("expected saved partial report with stopReason=step_limit and preserved sources, got %+v", reportsList2.Items)
	}

	// 4. Convert idea to project -> verify project memories carry over BOTH idea_origin (confirmed) and research reports (unconfirmed).
	convRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/ideas/"+ideaDTO.Id+"/project", map[string]any{}, cookies)
	if convRec.Code != http.StatusCreated {
		t.Fatalf("POST /ideas/{id}/project status = %d; body=%s", convRec.Code, convRec.Body.String())
	}
	var convResp generated.ConvertIdeaResponse
	decodeJSON(t, convRec.Body.Bytes(), &convResp)

	memRec := doJSON(t, srv, http.MethodGet, "/api/v1/workspaces/"+wsID+"/projects/"+convResp.ProjectId+"/memories", nil, cookies)
	if memRec.Code != http.StatusOK {
		t.Fatalf("GET /projects/{id}/memories status = %d; body=%s", memRec.Code, memRec.Body.String())
	}
	var memResp generated.ProjectMemoryListResponse
	decodeJSON(t, memRec.Body.Bytes(), &memResp)
	if len(memResp.Items) != 3 {
		t.Fatalf("expected 3 project memories (1 idea_origin + 2 research_report), got %d: %+v", len(memResp.Items), memResp.Items)
	}
	var originCount, unconfirmedResearchCount int
	for _, mem := range memResp.Items {
		switch mem.Kind {
		case generated.ProjectMemoryKindIdeaOrigin:
			if !mem.Confirmed {
				t.Fatalf("idea_origin memory must have confirmed=true")
			}
			originCount++
		case generated.ProjectMemoryKindResearchReport:
			if mem.Confirmed {
				t.Fatalf("carried-over research_report memory must have confirmed=false")
			}
			unconfirmedResearchCount++
		case generated.ProjectMemoryKindDecision, generated.ProjectMemoryKindHandoff, generated.ProjectMemoryKindNote:
			t.Fatalf("unexpected carried-over memory kind %q", mem.Kind)
		}
	}
	if originCount != 1 || unconfirmedResearchCount != 2 {
		t.Fatalf("unexpected memory breakdown: origin=%d research=%d", originCount, unconfirmedResearchCount)
	}

	// Verify manual project memory append (handoff / decision) persists and records timeline.
	addMemRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects/"+convResp.ProjectId+"/memories", map[string]any{
		"kind":    "handoff",
		"title":   "Next milestone handover",
		"content": "Finish frontend API integration with Hey API SDK and queryOptions.",
	}, cookies)
	if addMemRec.Code != http.StatusCreated {
		t.Fatalf("POST /projects/{id}/memories status = %d; body=%s", addMemRec.Code, addMemRec.Body.String())
	}
	var addedMem generated.ProjectMemory
	decodeJSON(t, addMemRec.Body.Bytes(), &addedMem)
	if addedMem.Kind != generated.ProjectMemoryKindHandoff || !addedMem.Confirmed {
		t.Fatalf("unexpected created project memory: %+v", addedMem)
	}

	// 5. Switch model manually in the existing session, send pinned follow-up, and compact history.
	switchRec := doJSON(t, srv, http.MethodPatch, "/api/v1/workspaces/"+wsID+"/harness/sessions/"+accepted.SessionId+"/model", map[string]any{
		"modelId": model2DTO.Id,
	}, cookies)
	if switchRec.Code != http.StatusOK {
		t.Fatalf("PATCH /harness/sessions/{id}/model status = %d; body=%s", switchRec.Code, switchRec.Body.String())
	}

	chatRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/harness/sessions/"+accepted.SessionId+"/messages", map[string]any{
		"content": "Pin this milestone constraint for v1.0.",
		"pinned":  true,
	}, cookies)
	if chatRec.Code != http.StatusOK {
		t.Fatalf("POST /harness/sessions/{id}/messages status = %d; body=%s", chatRec.Code, chatRec.Body.String())
	}
	var chatResp generated.SendHarnessMessageResponse
	decodeJSON(t, chatRec.Body.Bytes(), &chatResp)
	if !strings.Contains(chatResp.AssistantMessage.Content, "stub-chat-v2") {
		t.Fatalf("expected reply from switched model stub-chat-v2, got %q", chatResp.AssistantMessage.Content)
	}

	compactRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/harness/sessions/"+accepted.SessionId+"/compact", map[string]any{
		"keepRecentMessages": 2,
	}, cookies)
	if compactRec.Code != http.StatusOK {
		t.Fatalf("POST /harness/sessions/{id}/compact status = %d; body=%s", compactRec.Code, compactRec.Body.String())
	}
	var compacted generated.HarnessSession
	decodeJSON(t, compactRec.Body.Bytes(), &compacted)
	if compacted.CompactedBeforeSeq <= 0 || compacted.CompactedSummary == "" {
		t.Fatalf("expected non-empty compacted summary and watermark, got %+v", compacted)
	}

	// Verify AI usage accounting captured both models.
	usageRec := doJSON(t, srv, http.MethodGet, "/api/v1/workspaces/"+wsID+"/models/usage", nil, cookies)
	if usageRec.Code != http.StatusOK {
		t.Fatalf("GET /models/usage status = %d; body=%s", usageRec.Code, usageRec.Body.String())
	}
	var usageResp generated.AIUsageSummaryResponse
	decodeJSON(t, usageRec.Body.Bytes(), &usageResp)
	if usageResp.TotalRequests < 5 || usageResp.TotalTokens <= 0 {
		t.Fatalf("expected recorded harness LLM usage, got %+v", usageResp)
	}

	// 6. Revoke workspace membership directly in PG -> continuing session is rejected immediately with 403.
	if _, err := pool.Exec(t.Context(), `DELETE FROM access.workspace_members WHERE workspace_id = $1 AND user_id = $2`, wsID, userID); err != nil {
		t.Fatalf("revoke workspace membership: %v", err)
	}
	revokedRec := doJSON(t, srv, http.MethodPost, "/api/v1/workspaces/"+wsID+"/harness/sessions/"+accepted.SessionId+"/messages", map[string]any{
		"content": "Attempt after revocation",
	}, cookies)
	if revokedRec.Code != http.StatusForbidden {
		t.Fatalf("revoked member POST /messages status = %d, want 403; body=%s", revokedRec.Code, revokedRec.Body.String())
	}
}

func waitTaskSucceeded(t *testing.T, srv http.Handler, wsID, taskID string, cookies []*http.Cookie) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		rec := doJSON(t, srv, http.MethodGet, "/api/v1/workspaces/"+wsID+"/tasks/"+taskID, nil, cookies)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /tasks/%s status = %d; body=%s", taskID, rec.Code, rec.Body.String())
		}
		var task generated.BackgroundTask
		decodeJSON(t, rec.Body.Bytes(), &task)
		switch task.Status {
		case generated.BackgroundTaskStatusSucceeded:
			return
		case generated.BackgroundTaskStatusFailed, generated.BackgroundTaskStatusCanceled:
			t.Fatalf("task %s ended with status %s (err=%q)", taskID, task.Status, task.ErrorMessage)
		case generated.BackgroundTaskStatusQueued, generated.BackgroundTaskStatusRunning, generated.BackgroundTaskStatusCanceling:
			// Continue polling while queued, running, or canceling.
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for background task %s to succeed", taskID)
}
