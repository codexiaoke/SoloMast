// Package harness owns AI model profile management, budget enforcement, token
// and cost usage accounting, and (in B5) the native Go read-only cloud Agent Harness.
package harness

import (
	"context"
	"errors"
	"time"

	"solomast/internal/platform/id"
)

// ErrNotFound reports that the requested AI model profile does not exist or is invisible.
var ErrNotFound = errors.New("harness: not found")

// Provider identifies an external or local LLM protocol family.
type Provider string

const (
	// ProviderOpenAICompatible targets OpenAI and OpenAI-compatible HTTP endpoints.
	ProviderOpenAICompatible Provider = "openai_compatible"
	// ProviderAnthropic targets Anthropic Messages API endpoints.
	ProviderAnthropic Provider = "anthropic"
	// ProviderGemini targets Google Gemini API endpoints.
	ProviderGemini Provider = "gemini"
	// ProviderOllama targets local or remote Ollama inference servers.
	ProviderOllama Provider = "ollama"
)

// AccessMode controls ownership and sharing of an AI model profile within a workspace.
type AccessMode string

const (
	// AccessModePersonal restricts the model profile and quota strictly to its owner.
	AccessModePersonal AccessMode = "personal"
	// AccessModeTeam shares the model profile across authorized workspace members.
	AccessModeTeam AccessMode = "team"
	// AccessModeLocal represents a local model running on the panel host or an authorized device.
	AccessModeLocal AccessMode = "local"
)

// CostBasis clarifies how an estimated usage cost was derived (or marked unknown).
type CostBasis string

const (
	// CostBasisConfiguredRate indicates cost was calculated from the model's configured per-1M rates.
	CostBasisConfiguredRate CostBasis = "configured_rate"
	// CostBasisLocalZero indicates a local model with zero billed API cost.
	CostBasisLocalZero CostBasis = "local_zero"
	// CostBasisUnknown indicates pricing rates were not configured so cost is unknown.
	CostBasisUnknown CostBasis = "unknown"
)

// AIModel represents a configured AI model profile; API keys are referenced only by SecretID.
type AIModel struct {
	ID                    id.ModelID
	WorkspaceID           id.WorkspaceID
	Name                  string
	Provider              Provider
	ModelName             string
	BaseURL               string
	AccessMode            AccessMode
	OwnerUserID           id.UserID
	SecretID              id.SecretID
	DeviceLabel           string
	Enabled               bool
	InputCostPer1MMicros  int64
	OutputCostPer1MMicros int64
	CostKnown             bool
	MonthlyBudgetMicros   *int64
	MaxTokensPerRequest   int32
	CreatedBy             id.UserID
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

// CreateModelInput holds parameters for registering an AI model profile.
type CreateModelInput struct {
	ActorID               id.UserID
	WorkspaceID           id.WorkspaceID
	Name                  string
	Provider              Provider
	ModelName             string
	BaseURL               string
	AccessMode            AccessMode
	SecretID              id.SecretID
	DeviceLabel           string
	Enabled               *bool
	InputCostPer1MMicros  int64
	OutputCostPer1MMicros int64
	CostKnown             bool
	MonthlyBudgetMicros   *int64
	MaxTokensPerRequest   int32
}

// UpdateModelInput holds partial update fields for an existing AI model profile.
type UpdateModelInput struct {
	ActorID               id.UserID
	WorkspaceID           id.WorkspaceID
	ModelID               id.ModelID
	Name                  *string
	ModelName             *string
	BaseURL               *string
	SecretID              *id.SecretID
	ClearSecret           bool
	DeviceLabel           *string
	Enabled               *bool
	InputCostPer1MMicros  *int64
	OutputCostPer1MMicros *int64
	CostKnown             *bool
	MonthlyBudgetMicros   *int64
	ClearBudget           bool
	MaxTokensPerRequest   *int32
}

// UsageRecord records token consumption and optional estimated cost for one model call.
type UsageRecord struct {
	ID                  id.UsageID
	WorkspaceID         id.WorkspaceID
	ModelID             id.ModelID
	ActorID             id.UserID
	OperationID         id.OperationID
	ProjectID           id.ProjectID
	IdeaID              id.IdeaID
	Provider            Provider
	ModelName           string
	InputTokens         int64
	OutputTokens        int64
	TotalTokens         int64
	EstimatedCostMicros *int64
	CostBasis           CostBasis
	CreatedAt           time.Time
}

// RecordUsageInput captures token counts emitted by a single LLM invocation.
type RecordUsageInput struct {
	WorkspaceID  id.WorkspaceID
	ModelID      id.ModelID
	ActorID      id.UserID
	OperationID  id.OperationID
	ProjectID    id.ProjectID
	IdeaID       id.IdeaID
	InputTokens  int64
	OutputTokens int64
}

// UsageFilter filters aggregated usage summaries inside a workspace.
type UsageFilter struct {
	WorkspaceID id.WorkspaceID
	ModelID     id.ModelID
	ProjectID   id.ProjectID
	IdeaID      id.IdeaID
	From        *time.Time
	To          *time.Time
}

// ModelUsageBreakdown aggregates usage metrics for one configured model.
type ModelUsageBreakdown struct {
	ModelID             id.ModelID
	Provider            string
	ModelName           string
	RequestCount        int64
	InputTokens         int64
	OutputTokens        int64
	TotalTokens         int64
	KnownCostMicros     int64
	UnknownCostRequests int64
}

// UsageSummary aggregates workspace token usage and estimated cost across models.
type UsageSummary struct {
	TotalRequests       int64
	InputTokens         int64
	OutputTokens        int64
	TotalTokens         int64
	EstimatedCostMicros *int64
	UnknownCostRequests int64
	ByModel             []ModelUsageBreakdown
}

// AccessChecker defines the minimal workspace authorization interface required by harness.
type AccessChecker interface {
	CanReadWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
	CanWriteWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
}

// SecretAuthorizer verifies that a referenced secret exists in the workspace and
// is usable by the actor without exposing plaintext.
type SecretAuthorizer interface {
	CanUseSecret(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, secretID id.SecretID) error
}

// Store defines the persistence boundary owned by the harness domain.
type Store interface {
	CreateAIModel(ctx context.Context, model AIModel) (AIModel, error)
	GetAIModel(ctx context.Context, workspaceID id.WorkspaceID, modelID id.ModelID) (AIModel, error)
	ListAIModelsVisibleToUser(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) ([]AIModel, error)
	UpdateAIModel(ctx context.Context, model AIModel) (AIModel, error)
	DeleteAIModel(ctx context.Context, workspaceID id.WorkspaceID, modelID id.ModelID) (bool, error)

	InsertAIUsageRecord(ctx context.Context, rec UsageRecord) (UsageRecord, error)
	SumModelSpendMicrosSince(ctx context.Context, workspaceID id.WorkspaceID, modelID id.ModelID, since time.Time) (int64, error)
	SummarizeAIUsageByModel(ctx context.Context, filter UsageFilter) ([]ModelUsageBreakdown, error)
}
