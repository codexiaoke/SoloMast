package harness_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"solomast/internal/harness"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/id"
	"solomast/internal/providers/llm"
)

type revocableAccess struct {
	mu      sync.Mutex
	allowed map[string]bool
}

func newRevocableAccess() *revocableAccess {
	return &revocableAccess{allowed: make(map[string]bool)}
}

func (a *revocableAccess) Allow(wsID id.WorkspaceID, userID id.UserID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.allowed[wsID.String()+":"+userID.String()] = true
}

func (a *revocableAccess) Revoke(wsID id.WorkspaceID, userID id.UserID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.allowed, wsID.String()+":"+userID.String())
}

func (a *revocableAccess) CanReadWorkspace(_ context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.allowed[workspaceID.String()+":"+actorID.String()] {
		return nil
	}
	return apperr.Forbidden("WORKSPACE_ACCESS_DENIED", "workspace access denied")
}

func (a *revocableAccess) CanWriteWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error {
	return a.CanReadWorkspace(ctx, actorID, workspaceID)
}

type fakeSecretResolver struct {
	values map[id.SecretID]string
}

func (r *fakeSecretResolver) CanUseSecret(_ context.Context, _ id.UserID, _ id.WorkspaceID, secretID id.SecretID) error {
	if _, ok := r.values[secretID]; ok {
		return nil
	}
	return apperr.NotFound("SECRET_NOT_FOUND", "secret not found")
}

func (r *fakeSecretResolver) ResolveSecretValue(_ context.Context, _ id.UserID, _ id.WorkspaceID, secretID id.SecretID) (string, error) {
	v, ok := r.values[secretID]
	if !ok {
		return "", apperr.NotFound("SECRET_NOT_FOUND", "secret not found")
	}
	return v, nil
}

type fakeIdeaProjectReader struct {
	ideas    map[id.IdeaID]harness.IdeaSnapshot
	projects map[id.ProjectID]harness.ProjectSnapshot
}

func (r *fakeIdeaProjectReader) ReadIdeaForHarness(_ context.Context, _ id.UserID, _ id.WorkspaceID, ideaID id.IdeaID) (harness.IdeaSnapshot, error) {
	snap, ok := r.ideas[ideaID]
	if !ok {
		return harness.IdeaSnapshot{}, apperr.NotFound("IDEA_NOT_FOUND", "idea not found")
	}
	return snap, nil
}

func (r *fakeIdeaProjectReader) ReadProjectForHarness(_ context.Context, _ id.UserID, _ id.WorkspaceID, projectID id.ProjectID) (harness.ProjectSnapshot, error) {
	snap, ok := r.projects[projectID]
	if !ok {
		return harness.ProjectSnapshot{}, apperr.NotFound("PROJECT_NOT_FOUND", "project not found")
	}
	return snap, nil
}

type fakeWebSearcher struct {
	mu        sync.Mutex
	queries   []string
	resultsFn func(query string) []harness.ResearchSource
}

func (w *fakeWebSearcher) Search(_ context.Context, query string, _ int) ([]harness.ResearchSource, error) {
	w.mu.Lock()
	w.queries = append(w.queries, query)
	w.mu.Unlock()
	if w.resultsFn != nil {
		return w.resultsFn(query), nil
	}
	return []harness.ResearchSource{
		{
			Title:   "Public Benchmark 2026",
			URL:     "https://example.org/benchmark-2026",
			Snippet: "Comparative analysis of self-hosted orchestrators.",
		},
	}, nil
}

type scriptedLLMProvider struct {
	mu       sync.Mutex
	requests []llm.Request
	steps    []func(req llm.Request) (llm.Response, error)
}

func (p *scriptedLLMProvider) ProviderID() string {
	return "scripted"
}

func (p *scriptedLLMProvider) Complete(_ context.Context, req llm.Request) (llm.Response, error) {
	p.mu.Lock()
	idx := len(p.requests)
	p.requests = append(p.requests, req)
	var fn func(llm.Request) (llm.Response, error)
	if idx < len(p.steps) {
		fn = p.steps[idx]
	}
	p.mu.Unlock()

	if fn != nil {
		return fn(req)
	}
	return llm.Response{
		Content:      "Completed analysis.",
		InputTokens:  120,
		OutputTokens: 40,
		FinishReason: "stop",
	}, nil
}

func TestRestrictedToolGatewayRejectsMutatingToolsAndScrubsSecrets(t *testing.T) {
	t.Parallel()

	ws := id.NewWorkspace()
	user := id.NewUser()
	sec := id.NewSecret()
	ideaID := id.NewIdea()

	acc := newRevocableAccess()
	acc.Allow(ws, user)
	secs := &fakeSecretResolver{values: map[id.SecretID]string{sec: "sk-live-secret-99999999"}}
	store := newMemoryHarnessStore()
	searcher := &fakeWebSearcher{}

	provider := &scriptedLLMProvider{
		steps: []func(llm.Request) (llm.Response, error){
			func(req llm.Request) (llm.Response, error) {
				// Confirm mutating tools are never advertised in tool definitions.
				for _, td := range req.Tools {
					if td.Name == "exec_shell" || td.Name == "restart_container" || td.Name == "update_env" {
						t.Fatalf("restricted gateway exposed forbidden tool %q", td.Name)
					}
				}
				// Attempt forbidden mutating tools plus a web search containing leaked secrets.
				return llm.Response{
					ToolCalls: []llm.ToolCall{
						{ID: "call_1", Name: "restart_container", Arguments: json.RawMessage(`{"service":"api"}`)},
						{ID: "call_2", Name: "exec_shell", Arguments: json.RawMessage(`{"cmd":"rm -rf /"}`)},
						{ID: "call_3", Name: "web_search", Arguments: json.RawMessage(`{"query":"self hosted agent sk-secret-abcdef123456 password=hunter2"}`)},
					},
					InputTokens:  200,
					OutputTokens: 80,
				}, nil
			},
			func(req llm.Request) (llm.Response, error) {
				// Verify the tool results returned to the LLM refused mutating tools explicitly.
				var sawRefusal bool
				for _, msg := range req.Messages {
					if msg.Role == "tool" && msg.ToolName == "restart_container" && strings.Contains(msg.Content, "tool_not_supported") {
						sawRefusal = true
					}
				}
				if !sawRefusal {
					t.Fatalf("expected structured refusal for restart_container tool call")
				}
				return llm.Response{
					Content:      "I cannot restart containers or run shell commands from the cloud Harness. Recommendation: inspect docker logs on the target host.",
					InputTokens:  260,
					OutputTokens: 60,
				}, nil
			},
		},
	}

	svc, err := harness.New(
		store,
		acc,
		secs,
		clock.Fixed{Current: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)},
		harness.WithWebSearcher(searcher),
		harness.WithProviderFactory(func(_ llm.ProviderConfig) (llm.Provider, error) {
			return provider, nil
		}),
	)
	if err != nil {
		t.Fatalf("harness.New: %v", err)
	}

	ctx := t.Context()
	model, err := svc.CreateModel(ctx, harness.CreateModelInput{
		ActorID:     user,
		WorkspaceID: ws,
		Name:        "Stub OpenAI",
		Provider:    harness.ProviderOpenAICompatible,
		ModelName:   "gpt-4.1-mini",
		AccessMode:  harness.AccessModePersonal,
		SecretID:    sec,
	})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}

	sess, err := svc.CreateSession(ctx, harness.CreateSessionInput{
		ActorID:     user,
		WorkspaceID: ws,
		Title:       "Ops advice",
		ModelID:     model.ID,
		IdeaID:      ideaID,
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	res, err := svc.SendMessage(ctx, harness.SendMessageInput{
		ActorID:     user,
		WorkspaceID: ws,
		SessionID:   sess.ID,
		Content:     "Please restart container using sk-live-userleaked99999",
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if res.StopReason != harness.StopReasonCompleted {
		t.Fatalf("stopReason = %q, want completed", res.StopReason)
	}
	if strings.Contains(res.UserMessage.Content, "sk-live-userleaked99999") {
		t.Fatalf("user prompt secret was not redacted before persistence/LLM")
	}

	searcher.mu.Lock()
	defer searcher.mu.Unlock()
	if len(searcher.queries) != 1 {
		t.Fatalf("expected 1 search query, got %d", len(searcher.queries))
	}
	if strings.Contains(searcher.queries[0], "sk-secret-abcdef123456") || strings.Contains(searcher.queries[0], "hunter2") {
		t.Fatalf("outbound web search query leaked secret: %q", searcher.queries[0])
	}
}

func TestResearchCircuitBreakersPreservePartialReports(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name           string
		maxSteps       int
		maxTokens      int
		stepOutputToks int
		wantReason     harness.StopReason
	}{
		{
			name:           "step_limit",
			maxSteps:       2,
			maxTokens:      20_000,
			stepOutputToks: 100,
			wantReason:     harness.StopReasonStepLimit,
		},
		{
			name:           "token_budget",
			maxSteps:       6,
			maxTokens:      600,
			stepOutputToks: 500,
			wantReason:     harness.StopReasonTokenBudget,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ws := id.NewWorkspace()
			user := id.NewUser()
			ideaID := id.NewIdea()

			acc := newRevocableAccess()
			acc.Allow(ws, user)
			store := newMemoryHarnessStore()
			searcher := &fakeWebSearcher{}
			reader := &fakeIdeaProjectReader{
				ideas: map[id.IdeaID]harness.IdeaSnapshot{
					ideaID: {ID: ideaID, Title: "Distributed Backup CLI", Summary: "Encrypted snapshots"},
				},
			}

			// Endless tool-calling model that never invokes save_research_report on its own.
			provider := &scriptedLLMProvider{
				steps: []func(llm.Request) (llm.Response, error){
					func(_ llm.Request) (llm.Response, error) {
						return llm.Response{
							Content: "Initial market check found strong demand for restic wrappers.",
							ToolCalls: []llm.ToolCall{
								{ID: "tc_1", Name: "web_search", Arguments: json.RawMessage(`{"query":"self hosted backup cli"}`)},
							},
							InputTokens:  150,
							OutputTokens: tc.stepOutputToks,
						}, nil
					},
					func(_ llm.Request) (llm.Response, error) {
						return llm.Response{
							Content: "Secondary competitor scan indicates pricing around $15/mo.",
							ToolCalls: []llm.ToolCall{
								{ID: "tc_2", Name: "web_search", Arguments: json.RawMessage(`{"query":"backup cli pricing"}`)},
							},
							InputTokens:  150,
							OutputTokens: tc.stepOutputToks,
						}, nil
					},
					func(_ llm.Request) (llm.Response, error) {
						return llm.Response{
							Content: "Third step should never run under circuit breaker.",
							ToolCalls: []llm.ToolCall{
								{ID: "tc_3", Name: "web_search", Arguments: json.RawMessage(`{"query":"extra step"}`)},
							},
							InputTokens:  150,
							OutputTokens: tc.stepOutputToks,
						}, nil
					},
				},
			}

			svc, err := harness.New(
				store,
				acc,
				&fakeSecretResolver{},
				clock.Fixed{Current: time.Date(2026, 12, 30, 12, 15, 0, 0, time.UTC)},
				harness.WithIdeaReader(reader),
				harness.WithWebSearcher(searcher),
				harness.WithProviderFactory(func(_ llm.ProviderConfig) (llm.Provider, error) {
					return provider, nil
				}),
			)
			if err != nil {
				t.Fatalf("harness.New: %v", err)
			}

			ctx := t.Context()
			model, err := svc.CreateModel(ctx, harness.CreateModelInput{
				ActorID:     user,
				WorkspaceID: ws,
				Name:        "Local Qwen",
				Provider:    harness.ProviderOllama,
				ModelName:   "qwen2.5:14b",
				AccessMode:  harness.AccessModeLocal,
			})
			if err != nil {
				t.Fatalf("CreateModel: %v", err)
			}
			sess, err := svc.CreateSession(ctx, harness.CreateSessionInput{
				ActorID:     user,
				WorkspaceID: ws,
				Title:       "Research session",
				ModelID:     model.ID,
				IdeaID:      ideaID,
			})
			if err != nil {
				t.Fatalf("CreateSession: %v", err)
			}

			result, err := svc.ExecuteResearchJob(ctx, harness.ResearchJobPayload{
				WorkspaceID:    ws,
				ActorID:        user,
				TaskID:         id.NewTask(),
				OperationID:    id.NewOperation(),
				IdeaID:         ideaID,
				SessionID:      sess.ID,
				ModelID:        model.ID,
				Mode:           harness.ResearchModeComprehensive,
				Topic:          "Distributed Backup CLI",
				Question:       "Evaluate competitors and pricing",
				MaxSteps:       tc.maxSteps,
				MaxTokens:      tc.maxTokens,
				TimeoutSeconds: 60,
			})
			if err != nil {
				t.Fatalf("ExecuteResearchJob: %v", err)
			}
			if gotReason, _ := result["stopReason"].(string); gotReason != string(tc.wantReason) {
				t.Fatalf("stopReason = %q, want %q", gotReason, tc.wantReason)
			}

			reports, err := svc.ListIdeaResearchReports(ctx, user, ws, ideaID)
			if err != nil {
				t.Fatalf("ListIdeaResearchReports: %v", err)
			}
			if len(reports) != 1 {
				t.Fatalf("expected 1 preserved partial report, got %d", len(reports))
			}
			if reports[0].StopReason != tc.wantReason {
				t.Fatalf("saved report StopReason = %q, want %q", reports[0].StopReason, tc.wantReason)
			}
			if !strings.Contains(reports[0].MarkdownBody, "Partial conclusion") || !strings.Contains(reports[0].MarkdownBody, "Initial market check") {
				t.Fatalf("partial report body missing preserved findings: %q", reports[0].MarkdownBody)
			}
			if len(reports[0].OpenQuestions) == 0 {
				t.Fatalf("partial report should record openQuestions explaining early termination")
			}
		})
	}
}

func TestSessionModelSwitchCompactionPinningAndMidSessionRevocation(t *testing.T) {
	t.Parallel()

	ws := id.NewWorkspace()
	userA := id.NewUser()
	userB := id.NewUser()
	projectID := id.NewProject()

	acc := newRevocableAccess()
	acc.Allow(ws, userA)
	acc.Allow(ws, userB)

	store := newMemoryHarnessStore()
	reader := &fakeIdeaProjectReader{
		projects: map[id.ProjectID]harness.ProjectSnapshot{
			projectID: {ID: projectID, Name: "SoloMast Core", Slug: "solomast-core", Stage: "building"},
		},
	}

	var (
		mu             sync.Mutex
		seenModels     []string
		lastPromptMsgs []llm.Message
		revokeOnStep   bool
	)
	providerFactory := func(cfg llm.ProviderConfig) (llm.Provider, error) {
		return llmFuncProvider(func(_ context.Context, req llm.Request) (llm.Response, error) {
			mu.Lock()
			seenModels = append(seenModels, req.Model)
			lastPromptMsgs = append([]llm.Message(nil), req.Messages...)
			doRevoke := revokeOnStep
			revokeOnStep = false
			mu.Unlock()

			if doRevoke {
				// Simulate membership revocation mid-turn right before the tool call executes.
				acc.Revoke(ws, userA)
				return llm.Response{
					ToolCalls: []llm.ToolCall{
						{ID: "call_read", Name: "read_project", Arguments: json.RawMessage(`{"projectId":"` + projectID.String() + `"}`)},
					},
					InputTokens:  50,
					OutputTokens: 20,
				}, nil
			}
			return llm.Response{
				Content:      "Reply from " + req.Model + " (provider " + cfg.Provider + ")",
				InputTokens:  60,
				OutputTokens: 30,
			}, nil
		}), nil
	}

	// Low autoCompactThreshold forces automatic compaction after several turns.
	svc, err := harness.New(
		store,
		acc,
		&fakeSecretResolver{},
		clock.Fixed{Current: time.Date(2026, 12, 30, 12, 30, 0, 0, time.UTC)},
		harness.WithProjectReader(reader),
		harness.WithProviderFactory(providerFactory),
		harness.WithAutoCompactTokens(80),
	)
	if err != nil {
		t.Fatalf("harness.New: %v", err)
	}

	ctx := t.Context()
	model1, err := svc.CreateModel(ctx, harness.CreateModelInput{
		ActorID:     userA,
		WorkspaceID: ws,
		Name:        "Model One",
		Provider:    harness.ProviderOllama,
		ModelName:   "llama3.1:8b",
		AccessMode:  harness.AccessModeLocal,
	})
	if err != nil {
		t.Fatalf("CreateModel 1: %v", err)
	}
	model2, err := svc.CreateModel(ctx, harness.CreateModelInput{
		ActorID:     userA,
		WorkspaceID: ws,
		Name:        "Model Two",
		Provider:    harness.ProviderOllama,
		ModelName:   "qwen2.5:32b",
		AccessMode:  harness.AccessModeLocal,
	})
	if err != nil {
		t.Fatalf("CreateModel 2: %v", err)
	}

	sess, err := svc.CreateSession(ctx, harness.CreateSessionInput{
		ActorID:     userA,
		WorkspaceID: ws,
		Title:       "Architecture review",
		ModelID:     model1.ID,
		ProjectID:   projectID,
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	// Private session isolation: userB in the same workspace cannot access userA's session.
	if _, err := svc.GetSession(ctx, userB, ws, sess.ID); err == nil {
		t.Fatalf("expected userB to be denied userA's private session")
	}

	// Turn 1: Pinned requirement message must survive compaction verbatim.
	pinnedText := "PINNED_CONSTRAINT: Never use external SaaS databases; PostgreSQL 17 only."
	if _, err := svc.SendMessage(ctx, harness.SendMessageInput{
		ActorID:     userA,
		WorkspaceID: ws,
		SessionID:   sess.ID,
		Content:     pinnedText,
		Pinned:      true,
	}); err != nil {
		t.Fatalf("SendMessage pinned: %v", err)
	}

	// Turns 2-5: Add enough unpinned history to trigger automatic compaction.
	var sawAutoCompact bool
	for i := range 4 {
		turnRes, sendErr := svc.SendMessage(ctx, harness.SendMessageInput{
			ActorID:     userA,
			WorkspaceID: ws,
			SessionID:   sess.ID,
			Content:     strings.Repeat("Long unpinned analysis discussion turn "+string(rune('A'+i))+" ", 6),
		})
		if sendErr != nil {
			t.Fatalf("SendMessage turn %d: %v", i+2, sendErr)
		}
		if turnRes.AutoCompacted {
			sawAutoCompact = true
		}
	}
	if !sawAutoCompact {
		t.Fatalf("expected automatic compaction to trigger once active tokens exceeded threshold")
	}

	// Switch session model manually to model2 while preserving history & compaction summary.
	switched, err := svc.SwitchSessionModel(ctx, userA, ws, sess.ID, model2.ID)
	if err != nil {
		t.Fatalf("SwitchSessionModel: %v", err)
	}
	if switched.ModelID != model2.ID || switched.CompactedBeforeSeq == 0 {
		t.Fatalf("SwitchSessionModel lost compaction state or model: %+v", switched)
	}

	// Follow-up turn must run on model2, carry CompactedSummary in system prompt, AND preserve pinned message verbatim.
	if _, err := svc.SendMessage(ctx, harness.SendMessageInput{
		ActorID:     userA,
		WorkspaceID: ws,
		SessionID:   sess.ID,
		Content:     "Summarize our storage constraint.",
	}); err != nil {
		t.Fatalf("SendMessage after switch: %v", err)
	}

	mu.Lock()
	lastModel := seenModels[len(seenModels)-1]
	promptCopy := append([]llm.Message(nil), lastPromptMsgs...)
	mu.Unlock()
	if lastModel != "qwen2.5:32b" {
		t.Fatalf("model after switch = %q, want qwen2.5:32b", lastModel)
	}

	var sawCompactedSummary, sawPinnedVerbatim bool
	for _, pm := range promptCopy {
		if pm.Role == "system" && strings.Contains(pm.Content, "Compacted earlier conversation summary:") {
			sawCompactedSummary = true
		}
		if pm.Role == "user" && pm.Content == pinnedText {
			sawPinnedVerbatim = true
		}
	}
	if !sawCompactedSummary {
		t.Fatalf("expected compacted summary in system prompt after compaction")
	}
	if !sawPinnedVerbatim {
		t.Fatalf("expected pinned message to remain verbatim in prompt after compaction")
	}

	// Original rows must still exist in harness_messages for full audit lookup.
	detail, err := svc.GetSession(ctx, userA, ws, sess.ID)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if len(detail.Messages) < 12 {
		t.Fatalf("expected all original messages retained after compaction, got %d", len(detail.Messages))
	}

	// Revoking membership mid-run immediately halts read_project tool execution with 403.
	mu.Lock()
	revokeOnStep = true
	mu.Unlock()
	_, err = svc.SendMessage(ctx, harness.SendMessageInput{
		ActorID:     userA,
		WorkspaceID: ws,
		SessionID:   sess.ID,
		Content:     "Inspect project overview now.",
	})
	if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindForbidden {
		t.Fatalf("mid-turn revocation err = %v, want 403 Forbidden", err)
	}

	// Subsequent SendMessage from revoked user is rejected immediately.
	_, err = svc.SendMessage(ctx, harness.SendMessageInput{
		ActorID:     userA,
		WorkspaceID: ws,
		SessionID:   sess.ID,
		Content:     "Can I still chat?",
	})
	if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindForbidden {
		t.Fatalf("post-revocation SendMessage err = %v, want 403 Forbidden", err)
	}
}

type llmFuncProvider func(ctx context.Context, req llm.Request) (llm.Response, error)

func (llmFuncProvider) ProviderID() string {
	return "func"
}

func (f llmFuncProvider) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	return f(ctx, req)
}
