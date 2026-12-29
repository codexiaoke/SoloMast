package harness_test

import (
	"context"
	"testing"
	"time"

	"solomast/internal/harness"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/id"
)

type fakeAccess struct {
	allowed map[string]bool
}

func (f *fakeAccess) CanReadWorkspace(_ context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error {
	if f.allowed[workspaceID.String()+":"+actorID.String()] {
		return nil
	}
	return apperr.Forbidden("WORKSPACE_ACCESS_DENIED", "forbidden")
}

func (f *fakeAccess) CanWriteWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error {
	return f.CanReadWorkspace(ctx, actorID, workspaceID)
}

type fakeSecrets struct {
	valid map[id.SecretID]bool
}

func (f *fakeSecrets) CanUseSecret(_ context.Context, _ id.UserID, _ id.WorkspaceID, secretID id.SecretID) error {
	if f.valid[secretID] {
		return nil
	}
	return apperr.NotFound("SECRET_NOT_FOUND", "secret not found")
}

type memoryHarnessStore struct {
	models map[id.ModelID]harness.AIModel
	usages []harness.UsageRecord
}

func newMemoryHarnessStore() *memoryHarnessStore {
	return &memoryHarnessStore{
		models: make(map[id.ModelID]harness.AIModel),
	}
}

func (m *memoryHarnessStore) CreateAIModel(_ context.Context, model harness.AIModel) (harness.AIModel, error) {
	m.models[model.ID] = model
	return model, nil
}

func (m *memoryHarnessStore) GetAIModel(_ context.Context, wsID id.WorkspaceID, modelID id.ModelID) (harness.AIModel, error) {
	model, ok := m.models[modelID]
	if !ok || model.WorkspaceID != wsID {
		return harness.AIModel{}, harness.ErrNotFound
	}
	return model, nil
}

func (m *memoryHarnessStore) ListAIModelsVisibleToUser(_ context.Context, wsID id.WorkspaceID, userID id.UserID) ([]harness.AIModel, error) {
	var out []harness.AIModel
	for _, model := range m.models {
		if model.WorkspaceID != wsID {
			continue
		}
		if model.AccessMode == harness.AccessModePersonal && model.OwnerUserID != userID {
			continue
		}
		out = append(out, model)
	}
	return out, nil
}

func (m *memoryHarnessStore) UpdateAIModel(_ context.Context, model harness.AIModel) (harness.AIModel, error) {
	existing, ok := m.models[model.ID]
	if !ok || existing.WorkspaceID != model.WorkspaceID {
		return harness.AIModel{}, harness.ErrNotFound
	}
	m.models[model.ID] = model
	return model, nil
}

func (m *memoryHarnessStore) DeleteAIModel(_ context.Context, wsID id.WorkspaceID, modelID id.ModelID) (bool, error) {
	existing, ok := m.models[modelID]
	if !ok || existing.WorkspaceID != wsID {
		return false, nil
	}
	delete(m.models, modelID)
	return true, nil
}

func (m *memoryHarnessStore) InsertAIUsageRecord(_ context.Context, rec harness.UsageRecord) (harness.UsageRecord, error) {
	m.usages = append(m.usages, rec)
	return rec, nil
}

func (m *memoryHarnessStore) SumModelSpendMicrosSince(_ context.Context, wsID id.WorkspaceID, modelID id.ModelID, since time.Time) (int64, error) {
	var total int64
	for _, u := range m.usages {
		if u.WorkspaceID == wsID && u.ModelID == modelID && !u.CreatedAt.Before(since) && u.EstimatedCostMicros != nil {
			total += *u.EstimatedCostMicros
		}
	}
	return total, nil
}

func (m *memoryHarnessStore) SummarizeAIUsageByModel(_ context.Context, filter harness.UsageFilter) ([]harness.ModelUsageBreakdown, error) {
	byModel := make(map[id.ModelID]*harness.ModelUsageBreakdown)
	for _, u := range m.usages {
		if u.WorkspaceID != filter.WorkspaceID {
			continue
		}
		if !filter.ModelID.IsZero() && u.ModelID != filter.ModelID {
			continue
		}
		row, ok := byModel[u.ModelID]
		if !ok {
			row = &harness.ModelUsageBreakdown{
				ModelID:   u.ModelID,
				Provider:  string(u.Provider),
				ModelName: u.ModelName,
			}
			byModel[u.ModelID] = row
		}
		row.RequestCount++
		row.InputTokens += u.InputTokens
		row.OutputTokens += u.OutputTokens
		row.TotalTokens += u.TotalTokens
		if u.EstimatedCostMicros == nil {
			row.UnknownCostRequests++
		} else {
			row.KnownCostMicros += *u.EstimatedCostMicros
		}
	}
	out := make([]harness.ModelUsageBreakdown, 0, len(byModel))
	for _, row := range byModel {
		out = append(out, *row)
	}
	return out, nil
}

func TestModelManagementBudgetEnforcementAndPersonalIsolation(t *testing.T) {
	t.Parallel()

	ws := id.NewWorkspace()
	userA := id.NewUser()
	userB := id.NewUser()
	secA := id.NewSecret()

	acc := &fakeAccess{allowed: map[string]bool{
		ws.String() + ":" + userA.String(): true,
		ws.String() + ":" + userB.String(): true,
	}}
	secs := &fakeSecrets{valid: map[id.SecretID]bool{secA: true}}
	store := newMemoryHarnessStore()
	clk := clock.Fixed{Current: time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)}

	svc, err := harness.New(store, acc, secs, clk)
	if err != nil {
		t.Fatalf("harness.New: %v", err)
	}
	ctx := t.Context()

	// Create a personal OpenAI-compatible model with a $1.00 monthly budget and known per-1M pricing.
	budget := harness.USDToMicros(1.0)
	personalModel, err := svc.CreateModel(ctx, harness.CreateModelInput{
		ActorID:               userA,
		WorkspaceID:           ws,
		Name:                  "My GPT-4.1",
		Provider:              harness.ProviderOpenAICompatible,
		ModelName:             "gpt-4.1-mini",
		AccessMode:            harness.AccessModePersonal,
		SecretID:              secA,
		InputCostPer1MMicros:  harness.USDToMicros(2.0),
		OutputCostPer1MMicros: harness.USDToMicros(8.0),
		CostKnown:             true,
		MonthlyBudgetMicros:   &budget,
	})
	if err != nil {
		t.Fatalf("CreateModel personal: %v", err)
	}

	// Create a local Ollama model with default localhost URL and zero local cost.
	localModel, err := svc.CreateModel(ctx, harness.CreateModelInput{
		ActorID:     userA,
		WorkspaceID: ws,
		Name:        "Mac Studio Qwen",
		Provider:    harness.ProviderOllama,
		ModelName:   "qwen2.5:14b",
		AccessMode:  harness.AccessModeLocal,
		DeviceLabel: "mac-studio",
	})
	if err != nil {
		t.Fatalf("CreateModel local: %v", err)
	}
	if localModel.BaseURL != "http://127.0.0.1:11434" {
		t.Fatalf("expected default Ollama URL, got %q", localModel.BaseURL)
	}

	// User B sees local model but must NOT see user A's personal model.
	bModels, err := svc.ListModels(ctx, userB, ws)
	if err != nil {
		t.Fatalf("ListModels userB: %v", err)
	}
	if len(bModels) != 1 || bModels[0].ID != localModel.ID {
		t.Fatalf("userB visible models = %+v, want only local model", bModels)
	}
	if _, err := svc.GetModel(ctx, userB, ws, personalModel.ID); err == nil {
		t.Fatalf("expected userB to be denied userA's personal model")
	}

	// Record usage exceeding the $1.00 budget: 500k input ($1.00) + 10k output ($0.08) = $1.08.
	usage, err := svc.RecordUsage(ctx, harness.RecordUsageInput{
		WorkspaceID:  ws,
		ModelID:      personalModel.ID,
		ActorID:      userA,
		InputTokens:  500_000,
		OutputTokens: 10_000,
	})
	if err != nil {
		t.Fatalf("RecordUsage: %v", err)
	}
	if usage.CostBasis != harness.CostBasisConfiguredRate || usage.EstimatedCostMicros == nil || *usage.EstimatedCostMicros != 1_080_000 {
		t.Fatalf("unexpected usage cost: basis=%q micros=%v", usage.CostBasis, usage.EstimatedCostMicros)
	}

	// Resolving the exhausted model must fail explicitly with MODEL_BUDGET_EXCEEDED rather than auto-switching.
	_, err = svc.ResolveAuthorizedModel(ctx, userA, ws, personalModel.ID)
	if ae, ok := apperr.As(err); !ok || ae.Code != "MODEL_BUDGET_EXCEEDED" {
		t.Fatalf("ResolveAuthorizedModel over budget err = %v, want 409 MODEL_BUDGET_EXCEEDED", err)
	}

	// Local model usage records local_zero cost and summary aggregates cleanly.
	if _, err := svc.RecordUsage(ctx, harness.RecordUsageInput{
		WorkspaceID:  ws,
		ModelID:      localModel.ID,
		ActorID:      userA,
		InputTokens:  1000,
		OutputTokens: 500,
	}); err != nil {
		t.Fatalf("RecordUsage local: %v", err)
	}
	summary, err := svc.GetUsageSummary(ctx, userA, harness.UsageFilter{WorkspaceID: ws})
	if err != nil {
		t.Fatalf("GetUsageSummary: %v", err)
	}
	if summary.TotalRequests != 2 || summary.TotalTokens != 511_500 || summary.EstimatedCostMicros == nil || *summary.EstimatedCostMicros != 1_080_000 {
		t.Fatalf("unexpected usage summary: %+v", summary)
	}
}
