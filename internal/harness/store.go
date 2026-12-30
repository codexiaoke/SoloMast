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

// SecretResolver extends SecretAuthorizer with internal-only decryption at LLM call time.
type SecretResolver interface {
	SecretAuthorizer
	ResolveSecretValue(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, secretID id.SecretID) (string, error)
}

// ResearchMode distinguishes targeted investigation from comprehensive feasibility analysis.
type ResearchMode string

const (
	// ResearchModeFocused investigates a specific user question.
	ResearchModeFocused ResearchMode = "focused"
	// ResearchModeComprehensive evaluates market, competitors, feasibility, and open questions.
	ResearchModeComprehensive ResearchMode = "comprehensive"
)

// StopReason explains why a harness run or research loop terminated.
type StopReason string

const (
	// StopReasonCompleted indicates the model finished naturally.
	StopReasonCompleted StopReason = "completed"
	// StopReasonStepLimit indicates the hard per-run step limit halted execution.
	StopReasonStepLimit StopReason = "step_limit"
	// StopReasonTokenBudget indicates the hard per-run token budget halted execution.
	StopReasonTokenBudget StopReason = "token_budget"
	// StopReasonTimeout indicates the run deadline expired.
	StopReasonTimeout StopReason = "timeout"
	// StopReasonCanceled indicates the caller canceled the background task.
	StopReasonCanceled StopReason = "canceled"
)

// ResearchSource cites a public web source consulted during research.
type ResearchSource struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

// Session represents a private user-owned cloud Agent Harness conversation.
type Session struct {
	ID                 id.ConversationID
	WorkspaceID        id.WorkspaceID
	OwnerUserID        id.UserID
	Title              string
	ModelID            id.ModelID
	IdeaID             id.IdeaID
	ProjectID          id.ProjectID
	CompactedSummary   string
	CompactedBeforeSeq int32
	TotalTokens        int64
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// SessionMessage represents one persisted turn inside a harness Session.
type SessionMessage struct {
	ID            id.MessageID
	WorkspaceID   id.WorkspaceID
	SessionID     id.ConversationID
	Seq           int32
	Role          string
	Content       string
	ToolName      string
	ToolCallID    string
	ModelID       id.ModelID
	Pinned        bool
	TokenEstimate int32
	Metadata      map[string]any
	CreatedAt     time.Time
}

// ResearchReport represents a versioned cited Markdown research report attached to an idea.
type ResearchReport struct {
	ID            id.ReportID
	WorkspaceID   id.WorkspaceID
	IdeaID        id.IdeaID
	SessionID     id.ConversationID
	TaskID        id.TaskID
	OperationID   id.OperationID
	ActorID       id.UserID
	ModelID       id.ModelID
	Mode          ResearchMode
	Topic         string
	Question      string
	Summary       string
	MarkdownBody  string
	Sources       []ResearchSource
	OpenQuestions []string
	StopReason    StopReason
	CreatedAt     time.Time
}

// IdeaSnapshot provides sanitized read-only idea fields to the harness tool gateway.
type IdeaSnapshot struct {
	ID       id.IdeaID
	Title    string
	Summary  string
	Category string
	Tags     []string
	Status   string
}

// ProjectSnapshot provides sanitized read-only project fields to the harness tool gateway.
type ProjectSnapshot struct {
	ID      id.ProjectID
	Name    string
	Slug    string
	Summary string
	Stage   string
	RepoURL string
}

// IdeaReader fetches authorized workspace ideas for read-only harness inspection.
type IdeaReader interface {
	ReadIdeaForHarness(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, ideaID id.IdeaID) (IdeaSnapshot, error)
}

// ProjectReader fetches authorized workspace projects for read-only harness inspection.
type ProjectReader interface {
	ReadProjectForHarness(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) (ProjectSnapshot, error)
}

// WebSearcher performs public web searches using only sanitized public keywords.
type WebSearcher interface {
	Search(ctx context.Context, query string, maxResults int) ([]ResearchSource, error)
}

// EnqueueResearchTaskRequest carries non-sensitive task parameters to enqueue via River.
type EnqueueResearchTaskRequest struct {
	ActorID     id.UserID
	WorkspaceID id.WorkspaceID
	IdeaID      id.IdeaID
	Title       string
	Payload     map[string]any
}

// QueuedResearchTask identifies the persisted background task created for a research run.
type QueuedResearchTask struct {
	TaskID      id.TaskID
	OperationID id.OperationID
}

// ResearchTaskQueue bridges harness background research scheduling to the system task center.
type ResearchTaskQueue interface {
	EnqueueResearchTask(ctx context.Context, req EnqueueResearchTaskRequest) (QueuedResearchTask, error)
	UpdateResearchProgress(ctx context.Context, workspaceID id.WorkspaceID, taskID id.TaskID, step string, progress *int16) error
}

// StreamSink broadcasts live harness token deltas to authorized workspace SSE subscribers.
type StreamSink interface {
	PublishWorkspaceEvent(workspaceID id.WorkspaceID, eventType string, payload any)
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

	CreateHarnessSession(ctx context.Context, session Session) (Session, error)
	GetHarnessSession(ctx context.Context, workspaceID id.WorkspaceID, sessionID id.ConversationID) (Session, error)
	ListHarnessSessionsForOwner(ctx context.Context, workspaceID id.WorkspaceID, ownerID id.UserID) ([]Session, error)
	UpdateHarnessSessionModel(ctx context.Context, workspaceID id.WorkspaceID, sessionID id.ConversationID, modelID id.ModelID) (Session, error)
	UpdateHarnessSessionCompaction(ctx context.Context, workspaceID id.WorkspaceID, sessionID id.ConversationID, summary string, beforeSeq int32) (Session, error)
	AddHarnessSessionTokens(ctx context.Context, workspaceID id.WorkspaceID, sessionID id.ConversationID, delta int64) (Session, error)

	AppendHarnessMessage(ctx context.Context, msg SessionMessage) (SessionMessage, error)
	ListHarnessMessages(ctx context.Context, workspaceID id.WorkspaceID, sessionID id.ConversationID) ([]SessionMessage, error)

	InsertIdeaResearchReport(ctx context.Context, report ResearchReport) (ResearchReport, error)
	GetIdeaResearchReport(ctx context.Context, workspaceID id.WorkspaceID, ideaID id.IdeaID, reportID id.ReportID) (ResearchReport, error)
	ListIdeaResearchReports(ctx context.Context, workspaceID id.WorkspaceID, ideaID id.IdeaID) ([]ResearchReport, error)
}
