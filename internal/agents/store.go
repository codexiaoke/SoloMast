// Package agents manages external coding agent identities, hashed bearer
// credentials, per-project permission grants, and progress/handover reports.
package agents

import (
	"context"
	"errors"
	"time"

	"solomast/internal/platform/id"
)

// Sentinel errors returned by Store implementations and mapped by Service.
var (
	// ErrNotFound reports that the target agent or grant does not exist in the workspace.
	ErrNotFound = errors.New("agents: not found")
	// ErrProjectNotFound reports that the referenced project does not exist in the workspace.
	ErrProjectNotFound = errors.New("agents: project not found")
)

// Kind identifies how an external agent connects to the SoloMast panel.
type Kind string

const (
	// KindExternalMCP marks a remote Streamable HTTP MCP client.
	KindExternalMCP Kind = "external_mcp"
	// KindExternalCLI marks a local Go CLI or stdio MCP bridge client.
	KindExternalCLI Kind = "external_cli"
)

// ClientType identifies the external coding tool family for display and setup templates.
type ClientType string

const (
	// ClientClaudeCode marks Anthropic Claude Code.
	ClientClaudeCode ClientType = "claude_code"
	// ClientCodex marks OpenAI Codex CLI or agent.
	ClientCodex ClientType = "codex"
	// ClientCursor marks Cursor IDE.
	ClientCursor ClientType = "cursor"
	// ClientCustom marks any generic MCP or CLI client.
	ClientCustom ClientType = "custom"
)

// PermissionMode defines the maximum capability tier granted to an agent or project grant.
type PermissionMode string

const (
	// PermissionReadOnly allows reading project context, ideas, and tasks.
	PermissionReadOnly PermissionMode = "read_only"
	// PermissionDevelop allows reading context, creating/updating tasks, and pushing reports.
	PermissionDevelop PermissionMode = "develop"
	// PermissionOps includes develop permissions plus future deployment/ops preflights.
	PermissionOps PermissionMode = "ops"
)

// ReportStatus classifies a progress or handover report pushed by an external agent.
type ReportStatus string

const (
	// ReportStatusWorking indicates active ongoing implementation.
	ReportStatusWorking ReportStatus = "working"
	// ReportStatusBlocked indicates the agent is waiting on human input or a dependency.
	ReportStatusBlocked ReportStatus = "blocked"
	// ReportStatusHandoff indicates work is paused cleanly for another device or agent to resume.
	ReportStatusHandoff ReportStatus = "handoff"
	// ReportStatusCompleted indicates the assigned work item or slice finished.
	ReportStatusCompleted ReportStatus = "completed"
)

// ProjectGrant binds an external agent to a specific project with an explicit permission mode.
type ProjectGrant struct {
	ID             id.AgentGrantID
	WorkspaceID    id.WorkspaceID
	AgentID        id.AgentID
	ProjectID      id.ProjectID
	PermissionMode PermissionMode
	ExpiresAt      *time.Time
	CreatedBy      id.UserID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Report captures one external agent progress update or cross-device handover note.
type Report struct {
	AgentName    string
	DeviceLabel  string
	ID           id.AgentReportID
	WorkspaceID  id.WorkspaceID
	AgentID      id.AgentID
	ProjectID    id.ProjectID
	Status       ReportStatus
	Summary      string
	HandoverNote string
	Branch       string
	SyncState    string
	WorkItemID   string
	Files        []string
	DependsOn    []string
	Artifacts    string
	CreatedAt    time.Time
}

// Agent represents a registered external coding agent identity (plaintext tokens are never stored).
type Agent struct {
	ID             id.AgentID
	WorkspaceID    id.WorkspaceID
	Name           string
	Kind           Kind
	ClientType     ClientType
	DeviceLabel    string
	PermissionMode PermissionMode
	AllProjects    bool
	TokenHash      string
	TokenHint      string
	ExpiresAt      *time.Time
	RevokedAt      *time.Time
	LastSeenAt     *time.Time
	Grants         []ProjectGrant
	LatestReport   *Report
	CreatedBy      id.UserID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// IssuedToken pairs an Agent with its one-time plaintext bearer token returned on creation or rotation.
type IssuedToken struct {
	Agent Agent
	Token string
}

// AuthenticatedAgent carries verified identity and active project grants for an inbound MCP/API call.
type AuthenticatedAgent struct {
	Agent  Agent
	Grants []ProjectGrant
}

// CreateAgentInput holds parameters for registering a new external agent credential.
type CreateAgentInput struct {
	ActorID        id.UserID
	WorkspaceID    id.WorkspaceID
	Name           string
	Kind           Kind
	ClientType     ClientType
	DeviceLabel    string
	PermissionMode PermissionMode
	AllProjects    bool
	ProjectIDs     []id.ProjectID
	ExpiresInHours *int
	IPAddr         string
}

// UpsertGrantInput holds parameters for granting or updating a project permission for an agent.
type UpsertGrantInput struct {
	GrantID        id.AgentGrantID
	KeepExpiry     bool
	ActorID        id.UserID
	WorkspaceID    id.WorkspaceID
	AgentID        id.AgentID
	ProjectID      id.ProjectID
	PermissionMode PermissionMode
	ExpiresInHours *int
	IPAddr         string
}

// CreateReportInput holds parameters for recording an agent progress or handover report.
type CreateReportInput struct {
	ActorID      id.UserID
	WorkspaceID  id.WorkspaceID
	AgentID      id.AgentID
	ProjectID    id.ProjectID
	Status       ReportStatus
	Summary      string
	HandoverNote string
	Branch       string
	SyncState    string
	WorkItemID   string
	Files        []string
	DependsOn    []string
	Artifacts    string
	IPAddr       string
}

// TimelineRecord carries timeline event fields written inside the same transaction.
type TimelineRecord struct {
	ID           id.EventID
	WorkspaceID  id.WorkspaceID
	OperationID  id.OperationID
	EventType    string
	ActorID      id.UserID
	ProjectID    id.ProjectID
	ResourceType string
	ResourceID   string
	Summary      string
	Metadata     map[string]any
	OccurredAt   time.Time
}

// AuditRecord carries security audit fields written inside the same transaction.
type AuditRecord struct {
	ID          id.AuditID
	WorkspaceID id.WorkspaceID
	OperationID id.OperationID
	ActorID     id.UserID
	Action      string
	TargetType  string
	TargetID    string
	Result      string
	IPAddr      string
	Details     map[string]any
}

// AccessChecker verifies workspace member permissions before issuing or exercising agent grants.
type AccessChecker interface {
	CanReadWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
	CanWriteWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
}

// Store defines the persistence boundary owned by the agents domain.
type Store interface {
	Tx
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Tx defines transactional operations for external agents, project grants, and reports.
type Tx interface {
	CreateAgent(ctx context.Context, ag Agent) (Agent, error)
	GetAgent(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) (Agent, error)
	GetAgentByTokenHash(ctx context.Context, tokenHash string) (Agent, error)
	ListAgents(ctx context.Context, workspaceID id.WorkspaceID) ([]Agent, error)
	RevokeAgent(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) (Agent, error)
	RestoreAgent(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) (Agent, error)
	RotateAgentToken(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID, tokenHash, tokenHint string) (Agent, error)
	TouchAgentLastSeen(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) error
	DeleteAgent(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) (int64, error)

	UpsertProjectGrant(ctx context.Context, grant ProjectGrant) (ProjectGrant, error)
	UpdateProjectGrant(ctx context.Context, grant ProjectGrant, keepExpiry bool) (ProjectGrant, error)
	ListWorkspaceGrants(ctx context.Context, workspaceID id.WorkspaceID) ([]ProjectGrant, error)
	ListAgentGrants(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) ([]ProjectGrant, error)
	DeleteProjectGrant(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID, projectID id.ProjectID) (int64, error)

	CreateReport(ctx context.Context, rep Report) (Report, error)
	ListReportsByAgent(ctx context.Context, workspaceID id.WorkspaceID, agentID id.AgentID) ([]Report, error)
	ListProjectReports(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, perAgent, totalLimit int32) ([]Report, error)
	ListLatestReports(ctx context.Context, workspaceID id.WorkspaceID) ([]Report, error)

	RecordTimeline(ctx context.Context, rec TimelineRecord) error
	RecordAudit(ctx context.Context, rec AuditRecord) error
}
