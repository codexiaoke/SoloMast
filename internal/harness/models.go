package harness

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/providers/llm"
)

const (
	defaultMaxTokensPerRequest = 4096
	minMaxTokensPerRequest     = 64
	maxMaxTokensPerRequest     = 200_000
	defaultOllamaBaseURL       = "http://127.0.0.1:11434"
	microsPerUSD               = 1_000_000
)

// USDToMicros converts a non-negative USD amount into integer microdollars (1e-6 USD).
func USDToMicros(usd float64) int64 {
	if usd <= 0 {
		return 0
	}
	return int64(math.Round(usd * microsPerUSD))
}

// MicrosToUSD converts integer microdollars into a USD float64 for API responses.
func MicrosToUSD(micros int64) float64 {
	return float64(micros) / microsPerUSD
}

// ListModels returns all AI models visible to actorID in workspaceID (team/local models
// plus the actor's own personal models).
func (s *Service) ListModels(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) ([]AIModel, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	items, err := s.store.ListAIModelsVisibleToUser(ctx, workspaceID, actorID)
	if err != nil {
		return nil, fmt.Errorf("list ai models: %w", err)
	}
	return items, nil
}

// CreateModel registers a new personal, team, or local AI model profile.
// External providers store only a verified secret_id reference — never plaintext API keys.
func (s *Service) CreateModel(ctx context.Context, in CreateModelInput) (AIModel, error) {
	if in.WorkspaceID.IsZero() {
		return AIModel{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return AIModel{}, err
	}

	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 100 {
		return AIModel{}, apperr.InvalidArgument("INVALID_MODEL_NAME", "Model display name must be 1-100 characters.")
	}
	modelName := strings.TrimSpace(in.ModelName)
	if modelName == "" || len(modelName) > 120 {
		return AIModel{}, apperr.InvalidArgument("INVALID_MODEL_IDENTIFIER", "Provider model identifier must be 1-120 characters.")
	}
	if !isValidProvider(in.Provider) {
		return AIModel{}, apperr.InvalidArgument("INVALID_PROVIDER", "Unsupported AI model provider.")
	}
	if !isValidAccessMode(in.AccessMode) {
		return AIModel{}, apperr.InvalidArgument("INVALID_ACCESS_MODE", "Unsupported AI model access mode.")
	}

	baseURL := strings.TrimSpace(in.BaseURL)
	if baseURL == "" && in.Provider == ProviderOllama {
		baseURL = defaultOllamaBaseURL
	}
	if baseURL != "" {
		if err := validateBaseURL(baseURL); err != nil {
			return AIModel{}, err
		}
	}

	if !in.SecretID.IsZero() {
		if err := s.secrets.CanUseSecret(ctx, in.ActorID, in.WorkspaceID, in.SecretID); err != nil {
			return AIModel{}, err
		}
	}

	maxTokens := in.MaxTokensPerRequest
	if maxTokens == 0 {
		maxTokens = defaultMaxTokensPerRequest
	}
	if maxTokens < minMaxTokensPerRequest || maxTokens > maxMaxTokensPerRequest {
		return AIModel{}, apperr.InvalidArgument("INVALID_MAX_TOKENS", "maxTokensPerRequest must be between 64 and 200000.")
	}
	if in.InputCostPer1MMicros < 0 || in.OutputCostPer1MMicros < 0 {
		return AIModel{}, apperr.InvalidArgument("INVALID_COST_RATE", "Token cost rates must be non-negative.")
	}
	if in.MonthlyBudgetMicros != nil && *in.MonthlyBudgetMicros < 0 {
		return AIModel{}, apperr.InvalidArgument("INVALID_BUDGET", "Monthly budget must be non-negative.")
	}

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	var ownerUserID id.UserID
	if in.AccessMode == AccessModePersonal {
		ownerUserID = in.ActorID
	}

	costKnown := in.CostKnown || in.InputCostPer1MMicros > 0 || in.OutputCostPer1MMicros > 0 || in.Provider == ProviderOllama

	created, err := s.store.CreateAIModel(ctx, AIModel{
		ID:                    id.NewModel(),
		WorkspaceID:           in.WorkspaceID,
		Name:                  name,
		Provider:              in.Provider,
		ModelName:             modelName,
		BaseURL:               baseURL,
		AccessMode:            in.AccessMode,
		OwnerUserID:           ownerUserID,
		SecretID:              in.SecretID,
		DeviceLabel:           strings.TrimSpace(in.DeviceLabel),
		Enabled:               enabled,
		InputCostPer1MMicros:  in.InputCostPer1MMicros,
		OutputCostPer1MMicros: in.OutputCostPer1MMicros,
		CostKnown:             costKnown,
		MonthlyBudgetMicros:   in.MonthlyBudgetMicros,
		MaxTokensPerRequest:   maxTokens,
		CreatedBy:             in.ActorID,
	})
	if err != nil {
		return AIModel{}, fmt.Errorf("create ai model: %w", err)
	}
	return created, nil
}

// GetModel returns an authorized AI model profile visible to actorID.
func (s *Service) GetModel(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, modelID id.ModelID) (AIModel, error) {
	if workspaceID.IsZero() || modelID.IsZero() {
		return AIModel{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and model ID are required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return AIModel{}, err
	}
	model, err := s.store.GetAIModel(ctx, workspaceID, modelID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return AIModel{}, apperr.NotFound("MODEL_NOT_FOUND", "AI model profile not found in this workspace.")
		}
		return AIModel{}, fmt.Errorf("get ai model: %w", err)
	}
	if model.AccessMode == AccessModePersonal && model.OwnerUserID != actorID {
		return AIModel{}, apperr.NotFound("MODEL_NOT_FOUND", "AI model profile not found in this workspace.")
	}
	return model, nil
}

// UpdateModel patches mutable settings on an existing AI model profile.
func (s *Service) UpdateModel(ctx context.Context, in UpdateModelInput) (AIModel, error) {
	if in.WorkspaceID.IsZero() || in.ModelID.IsZero() {
		return AIModel{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and model ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return AIModel{}, err
	}

	current, err := s.GetModel(ctx, in.ActorID, in.WorkspaceID, in.ModelID)
	if err != nil {
		return AIModel{}, err
	}

	next := current
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || len(name) > 100 {
			return AIModel{}, apperr.InvalidArgument("INVALID_MODEL_NAME", "Model display name must be 1-100 characters.")
		}
		next.Name = name
	}
	if in.ModelName != nil {
		mn := strings.TrimSpace(*in.ModelName)
		if mn == "" || len(mn) > 120 {
			return AIModel{}, apperr.InvalidArgument("INVALID_MODEL_IDENTIFIER", "Provider model identifier must be 1-120 characters.")
		}
		next.ModelName = mn
	}
	if in.BaseURL != nil {
		baseURL := strings.TrimSpace(*in.BaseURL)
		if baseURL != "" {
			if err := validateBaseURL(baseURL); err != nil {
				return AIModel{}, err
			}
		}
		next.BaseURL = baseURL
	}
	if in.ClearSecret {
		next.SecretID = ""
	} else if in.SecretID != nil {
		if !in.SecretID.IsZero() {
			if err := s.secrets.CanUseSecret(ctx, in.ActorID, in.WorkspaceID, *in.SecretID); err != nil {
				return AIModel{}, err
			}
		}
		next.SecretID = *in.SecretID
	}
	if in.DeviceLabel != nil {
		next.DeviceLabel = strings.TrimSpace(*in.DeviceLabel)
	}
	if in.Enabled != nil {
		next.Enabled = *in.Enabled
	}
	if in.InputCostPer1MMicros != nil {
		if *in.InputCostPer1MMicros < 0 {
			return AIModel{}, apperr.InvalidArgument("INVALID_COST_RATE", "Token cost rates must be non-negative.")
		}
		next.InputCostPer1MMicros = *in.InputCostPer1MMicros
	}
	if in.OutputCostPer1MMicros != nil {
		if *in.OutputCostPer1MMicros < 0 {
			return AIModel{}, apperr.InvalidArgument("INVALID_COST_RATE", "Token cost rates must be non-negative.")
		}
		next.OutputCostPer1MMicros = *in.OutputCostPer1MMicros
	}
	if in.CostKnown != nil {
		next.CostKnown = *in.CostKnown
	}
	if in.ClearBudget {
		next.MonthlyBudgetMicros = nil
	} else if in.MonthlyBudgetMicros != nil {
		if *in.MonthlyBudgetMicros < 0 {
			return AIModel{}, apperr.InvalidArgument("INVALID_BUDGET", "Monthly budget must be non-negative.")
		}
		b := *in.MonthlyBudgetMicros
		next.MonthlyBudgetMicros = &b
	}
	if in.MaxTokensPerRequest != nil {
		if *in.MaxTokensPerRequest < minMaxTokensPerRequest || *in.MaxTokensPerRequest > maxMaxTokensPerRequest {
			return AIModel{}, apperr.InvalidArgument("INVALID_MAX_TOKENS", "maxTokensPerRequest must be between 64 and 200000.")
		}
		next.MaxTokensPerRequest = *in.MaxTokensPerRequest
	}

	updated, err := s.store.UpdateAIModel(ctx, next)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return AIModel{}, apperr.NotFound("MODEL_NOT_FOUND", "AI model profile not found in this workspace.")
		}
		return AIModel{}, fmt.Errorf("update ai model: %w", err)
	}
	return updated, nil
}

// ProbeModelResult describes an explicit upstream reachability check for a model profile.
type ProbeModelResult struct {
	OK         bool
	StatusCode int
	LatencyMs  int64
	Message    string
	CheckedAt  time.Time
}

// ProbeModel checks upstream connectivity and latency for a model visible to actorID
// without consuming generation tokens or exposing plaintext credentials.
func (s *Service) ProbeModel(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, modelID id.ModelID) (ProbeModelResult, error) {
	model, err := s.GetModel(ctx, actorID, workspaceID, modelID)
	if err != nil {
		return ProbeModelResult{}, err
	}

	var apiKey string
	if !model.SecretID.IsZero() {
		if s.secretResolver == nil {
			return ProbeModelResult{}, apperr.Unavailable("SECRET_RESOLVER_UNAVAILABLE", "Secret resolver is not configured.", nil)
		}
		apiKey, err = s.secretResolver.ResolveSecretValue(ctx, actorID, workspaceID, model.SecretID)
		if err != nil {
			return ProbeModelResult{}, err
		}
	}

	res, err := llm.Probe(ctx, llm.ProviderConfig{
		Provider: string(model.Provider),
		BaseURL:  model.BaseURL,
		APIKey:   apiKey,
	})
	if err != nil {
		return ProbeModelResult{}, fmt.Errorf("probe model %s: %w", model.ID, err)
	}
	return ProbeModelResult{
		OK:         res.OK,
		StatusCode: res.StatusCode,
		LatencyMs:  res.LatencyMs,
		Message:    res.Message,
		CheckedAt:  s.clock.Now().UTC(),
	}, nil
}

// DeleteModel removes an AI model profile visible to actorID.
func (s *Service) DeleteModel(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, modelID id.ModelID) error {
	if workspaceID.IsZero() || modelID.IsZero() {
		return apperr.InvalidArgument("INVALID_ID", "Workspace ID and model ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return err
	}
	if _, err := s.GetModel(ctx, actorID, workspaceID, modelID); err != nil {
		return err
	}
	deleted, err := s.store.DeleteAIModel(ctx, workspaceID, modelID)
	if err != nil {
		return fmt.Errorf("delete ai model: %w", err)
	}
	if !deleted {
		return apperr.NotFound("MODEL_NOT_FOUND", "AI model profile not found in this workspace.")
	}
	return nil
}

// ResolveAuthorizedModel loads a manually selected model, verifies it is enabled
// and within its monthly budget, and refuses automatic silent failover per PRD 4.6.
func (s *Service) ResolveAuthorizedModel(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, modelID id.ModelID) (AIModel, error) {
	model, err := s.GetModel(ctx, actorID, workspaceID, modelID)
	if err != nil {
		return AIModel{}, err
	}
	if !model.Enabled {
		return AIModel{}, apperr.Conflict("MODEL_DISABLED", "The selected model is disabled; choose another model manually.")
	}
	if model.MonthlyBudgetMicros != nil {
		now := s.clock.Now().UTC()
		monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		spent, err := s.store.SumModelSpendMicrosSince(ctx, workspaceID, model.ID, monthStart)
		if err != nil {
			return AIModel{}, fmt.Errorf("check model monthly spend: %w", err)
		}
		if spent >= *model.MonthlyBudgetMicros {
			// Never auto-switch models or borrow another quota; surface budget exhaustion explicitly.
			return AIModel{}, apperr.Conflict("MODEL_BUDGET_EXCEEDED", "The selected model has reached its monthly budget limit; select another model manually.")
		}
	}
	return model, nil
}

// RecordUsage persists token counts and estimated cost (or unknown basis) for one LLM call.
func (s *Service) RecordUsage(ctx context.Context, in RecordUsageInput) (UsageRecord, error) {
	if in.WorkspaceID.IsZero() || in.ModelID.IsZero() || in.ActorID.IsZero() {
		return UsageRecord{}, apperr.InvalidArgument("INVALID_USAGE_RECORD", "Workspace ID, model ID, and actor ID are required.")
	}
	if in.InputTokens < 0 || in.OutputTokens < 0 {
		return UsageRecord{}, apperr.InvalidArgument("INVALID_TOKEN_COUNT", "Token counts must be non-negative.")
	}

	model, err := s.store.GetAIModel(ctx, in.WorkspaceID, in.ModelID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return UsageRecord{}, apperr.NotFound("MODEL_NOT_FOUND", "AI model profile not found in this workspace.")
		}
		return UsageRecord{}, fmt.Errorf("load model for usage: %w", err)
	}

	costMicros, basis := estimateUsageCost(model, in.InputTokens, in.OutputTokens)
	rec, err := s.store.InsertAIUsageRecord(ctx, UsageRecord{
		ID:                  id.NewUsage(),
		WorkspaceID:         in.WorkspaceID,
		ModelID:             model.ID,
		ActorID:             in.ActorID,
		OperationID:         in.OperationID,
		ProjectID:           in.ProjectID,
		IdeaID:              in.IdeaID,
		Provider:            model.Provider,
		ModelName:           model.ModelName,
		InputTokens:         in.InputTokens,
		OutputTokens:        in.OutputTokens,
		TotalTokens:         in.InputTokens + in.OutputTokens,
		EstimatedCostMicros: costMicros,
		CostBasis:           basis,
		CreatedAt:           s.clock.Now().UTC(),
	})
	if err != nil {
		return UsageRecord{}, fmt.Errorf("insert ai usage record: %w", err)
	}
	return rec, nil
}

// GetUsageSummary aggregates workspace token usage and estimated costs by model.
func (s *Service) GetUsageSummary(ctx context.Context, actorID id.UserID, filter UsageFilter) (UsageSummary, error) {
	if filter.WorkspaceID.IsZero() {
		return UsageSummary{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, filter.WorkspaceID); err != nil {
		return UsageSummary{}, err
	}
	if filter.From != nil && filter.To != nil && filter.From.After(*filter.To) {
		return UsageSummary{}, apperr.InvalidArgument("INVALID_TIME_RANGE", "Parameter 'from' must not be after 'to'.")
	}

	rows, err := s.store.SummarizeAIUsageByModel(ctx, filter)
	if err != nil {
		return UsageSummary{}, fmt.Errorf("summarize ai usage: %w", err)
	}

	summary := UsageSummary{
		ByModel: rows,
	}
	var knownTotalCost int64
	hasKnownCost := false
	for _, row := range rows {
		summary.TotalRequests += row.RequestCount
		summary.InputTokens += row.InputTokens
		summary.OutputTokens += row.OutputTokens
		summary.TotalTokens += row.TotalTokens
		summary.UnknownCostRequests += row.UnknownCostRequests
		if row.RequestCount > row.UnknownCostRequests {
			knownTotalCost += row.KnownCostMicros
			hasKnownCost = true
		}
	}
	if hasKnownCost {
		summary.EstimatedCostMicros = &knownTotalCost
	}
	return summary, nil
}

func estimateUsageCost(model AIModel, inputTokens, outputTokens int64) (*int64, CostBasis) {
	if model.Provider == ProviderOllama && model.InputCostPer1MMicros == 0 && model.OutputCostPer1MMicros == 0 {
		zero := int64(0)
		return &zero, CostBasisLocalZero
	}
	if !model.CostKnown {
		return nil, CostBasisUnknown
	}
	// Rate is stored in microdollars per 1,000,000 tokens; use float64 intermediate to prevent int64 overflow.
	inCost := (float64(inputTokens) * float64(model.InputCostPer1MMicros)) / 1_000_000.0
	outCost := (float64(outputTokens) * float64(model.OutputCostPer1MMicros)) / 1_000_000.0
	total := int64(math.Round(inCost + outCost))
	return &total, CostBasisConfiguredRate
}

func validateBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return apperr.InvalidArgument("INVALID_BASE_URL", "Base URL must be a valid http or https URL.")
	}
	return nil
}

func isValidProvider(p Provider) bool {
	switch p {
	case ProviderOpenAICompatible, ProviderAnthropic, ProviderGemini, ProviderOllama:
		return true
	default:
		return false
	}
}

func isValidAccessMode(m AccessMode) bool {
	switch m {
	case AccessModePersonal, AccessModeTeam, AccessModeLocal:
		return true
	default:
		return false
	}
}
