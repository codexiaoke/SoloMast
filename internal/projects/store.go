// Package projects owns the workspace-scoped idea pool, idempotent idea-to-project
// conversion, and managed project lifecycle domain rules.
package projects

import (
	"context"
	"errors"
	"time"

	"solomast/internal/platform/id"
)

// Sentinel errors returned by Store implementations and mapped by Service.
var (
	// ErrNotFound reports that the target idea or project does not exist in the workspace.
	ErrNotFound = errors.New("projects: not found")
	// ErrSlugConflict reports that another project in the same workspace uses the slug.
	ErrSlugConflict = errors.New("projects: slug conflict")
	// ErrIdeaAlreadyConverted reports a unique conflict on (workspace_id, source_idea_id).
	ErrIdeaAlreadyConverted = errors.New("projects: idea already converted")
	// ErrCategoryConflict reports that another category with the same name exists in the workspace.
	ErrCategoryConflict = errors.New("projects: category name conflict")
)

// IdeaStatus tracks an idea's lifecycle state in the idea pool.
type IdeaStatus string

const (
	// IdeaStatusActive is the default editable idea state.
	IdeaStatusActive IdeaStatus = "active"
	// IdeaStatusShelved marks an idea deferred for later consideration.
	IdeaStatusShelved IdeaStatus = "shelved"
	// IdeaStatusArchived marks an idea closed without conversion.
	IdeaStatusArchived IdeaStatus = "archived"
	// IdeaStatusConverted marks an idea that has been converted into a project.
	IdeaStatusConverted IdeaStatus = "converted"
)

// ProjectStage tracks a project's high-level lifecycle stage.
type ProjectStage string

const (
	// StageDiscovery is the initial requirements and discovery stage.
	StageDiscovery ProjectStage = "discovery"
	// StagePlanning covers technical design and iteration planning.
	StagePlanning ProjectStage = "planning"
	// StageBuilding covers active implementation.
	StageBuilding ProjectStage = "building"
	// StageTesting covers verification and acceptance testing.
	StageTesting ProjectStage = "testing"
	// StageLaunched marks a project live for users.
	StageLaunched ProjectStage = "launched"
	// StagePaused marks a temporarily paused project.
	StagePaused ProjectStage = "paused"
	// StageArchived marks a retired project kept for history.
	StageArchived ProjectStage = "archived"
)

// ProjectVisibility controls who within a workspace can view a project.
type ProjectVisibility string

const (
	// VisibilityPrivate restricts access to the creator and explicit invitees.
	VisibilityPrivate ProjectVisibility = "private"
	// VisibilityTeam allows workspace team members to view project overview.
	VisibilityTeam ProjectVisibility = "team"
	// VisibilityMembers restricts access to selected members or groups.
	VisibilityMembers ProjectVisibility = "members"
)

// Idea represents a workspace-scoped idea pool entry.
type Idea struct {
	ID          id.IdeaID
	WorkspaceID id.WorkspaceID
	Title       string
	Summary     string
	CategoryID  id.CategoryID
	Category    string
	Tags        []string
	Status      IdeaStatus
	Starred     bool
	Pinned      bool
	ProjectID   id.ProjectID
	CreatedBy   id.UserID
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// IdeaCategory represents a workspace-scoped custom idea classification.
type IdeaCategory struct {
	ID          id.CategoryID
	WorkspaceID id.WorkspaceID
	Name        string
	SortOrder   int
	IdeaCount   int64
	CreatedBy   id.UserID
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// CreateIdeaCategoryInput holds parameters for creating a workspace-scoped idea category.
type CreateIdeaCategoryInput struct {
	ActorID     id.UserID
	WorkspaceID id.WorkspaceID
	Name        string
	SortOrder   int
	IPAddr      string
}

// UpdateIdeaCategoryInput holds partial patch fields for renaming or reordering a category.
type UpdateIdeaCategoryInput struct {
	ActorID     id.UserID
	WorkspaceID id.WorkspaceID
	CategoryID  id.CategoryID
	Name        *string
	SortOrder   *int
	IPAddr      string
}

// Project represents a workspace-scoped managed project.
type Project struct {
	ID           id.ProjectID
	WorkspaceID  id.WorkspaceID
	Name         string
	Slug         string
	Summary      string
	Stage        ProjectStage
	Visibility   ProjectVisibility
	RepoURL      string
	Metadata     map[string]any
	SourceIdeaID id.IdeaID
	CreatedBy    id.UserID
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// ListIdeasFilter filters paginated idea pool queries inside a single workspace.
type ListIdeasFilter struct {
	WorkspaceID id.WorkspaceID
	Status      *IdeaStatus
	Category    *string
	Tag         *string
	Starred     *bool
	Pinned      *bool
	Query       *string
	Limit       int
	Offset      int
}

// IdeasPage holds a page of ideas and the total matching row count.
type IdeasPage struct {
	Items  []Idea
	Total  int64
	Limit  int
	Offset int
}

// CreateIdeaInput holds validated parameters for capturing a new idea.
type CreateIdeaInput struct {
	ActorID     id.UserID
	WorkspaceID id.WorkspaceID
	Title       string
	Summary     string
	CategoryID  id.CategoryID
	Category    string
	Tags        []string
	Starred     bool
	Pinned      bool
	IPAddr      string
}

// UpdateIdeaInput holds partial patch fields for editing an existing idea.
type UpdateIdeaInput struct {
	ActorID     id.UserID
	WorkspaceID id.WorkspaceID
	IdeaID      id.IdeaID
	Title       *string
	Summary     *string
	CategoryID  *id.CategoryID
	Category    *string
	Tags        *[]string
	Status      *IdeaStatus
	Starred     *bool
	Pinned      *bool
	IPAddr      string
}

// ConvertIdeaInput holds inputs for idempotently converting an idea into a project.
type ConvertIdeaInput struct {
	ActorID     id.UserID
	WorkspaceID id.WorkspaceID
	IdeaID      id.IdeaID
	Name        string
	Slug        string
	Summary     string
	Stage       ProjectStage
	Visibility  ProjectVisibility
	IPAddr      string
}

// ConvertIdeaResult returns the resulting project and whether this call created it.
type ConvertIdeaResult struct {
	ProjectID id.ProjectID
	Created   bool
	Project   Project
}

// ListProjectsFilter filters paginated project queries inside a single workspace.
type ListProjectsFilter struct {
	WorkspaceID id.WorkspaceID
	Stage       *ProjectStage
	Query       *string
	Limit       int
	Offset      int
}

// ProjectPage holds a page of projects and the total matching row count.
type ProjectPage struct {
	Items  []Project
	Total  int64
	Limit  int
	Offset int
}

// CreateProjectInput holds parameters for directly registering a project.
type CreateProjectInput struct {
	ActorID     id.UserID
	WorkspaceID id.WorkspaceID
	Name        string
	Slug        string
	Summary     string
	Stage       ProjectStage
	Visibility  ProjectVisibility
	RepoURL     string
	Metadata    map[string]any
	IPAddr      string
}

// UpdateProjectInput holds partial patch fields for updating a project.
type UpdateProjectInput struct {
	ActorID     id.UserID
	WorkspaceID id.WorkspaceID
	ProjectID   id.ProjectID
	Name        *string
	Slug        *string
	Summary     *string
	Stage       *ProjectStage
	Visibility  *ProjectVisibility
	RepoURL     *string
	Metadata    *map[string]any
	IPAddr      string
}

// ProjectMemoryKind classifies a project memory record.
type ProjectMemoryKind string

const (
	// MemoryKindIdeaOrigin records the original idea converted into this project.
	MemoryKindIdeaOrigin ProjectMemoryKind = "idea_origin"
	// MemoryKindResearchReport stores a carried-over research report as unconfirmed reference material.
	MemoryKindResearchReport ProjectMemoryKind = "research_report"
	// MemoryKindDecision records a confirmed architectural or product decision.
	MemoryKindDecision ProjectMemoryKind = "decision"
	// MemoryKindHandoff records a cross-machine or cross-agent handoff brief.
	MemoryKindHandoff ProjectMemoryKind = "handoff"
	// MemoryKindNote records general project notes.
	MemoryKindNote ProjectMemoryKind = "note"
)

// ProjectMemory represents a workspace-scoped project memory entry.
type ProjectMemory struct {
	ID          id.MemoryID
	WorkspaceID id.WorkspaceID
	ProjectID   id.ProjectID
	Kind        ProjectMemoryKind
	Title       string
	Content     string
	SourceType  string
	SourceID    string
	Confirmed   bool
	Metadata    map[string]any
	CreatedBy   id.UserID
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// CreateProjectMemoryInput holds parameters for appending a handover note,
// architectural decision (ADR), or general note to a project's memory log.
type CreateProjectMemoryInput struct {
	ActorID       id.UserID
	WorkspaceID   id.WorkspaceID
	ProjectID     id.ProjectID
	AgentID       id.AgentID
	AgentReportID id.AgentReportID
	Kind          ProjectMemoryKind
	Title         string
	Content       string
	Confirmed     *bool
	Metadata      map[string]any
	IPAddr        string
}

// WorkItemStatus tracks a task or inbox item's lifecycle state.
type WorkItemStatus string

const (
	// WorkItemStatusInbox holds quick unscheduled captures visible only to the creator.
	WorkItemStatusInbox WorkItemStatus = "inbox"
	// WorkItemStatusTodo marks a queued task ready to start.
	WorkItemStatusTodo WorkItemStatus = "todo"
	// WorkItemStatusDoing marks an actively progressing task.
	WorkItemStatusDoing WorkItemStatus = "doing"
	// WorkItemStatusReview marks a task awaiting verification or acceptance.
	WorkItemStatusReview WorkItemStatus = "review"
	// WorkItemStatusDone marks a completed task.
	WorkItemStatusDone WorkItemStatus = "done"
	// WorkItemStatusCanceled marks an abandoned task retained for history.
	WorkItemStatusCanceled WorkItemStatus = "canceled"
)

// WorkItemPriority expresses scheduling urgency for a work item.
type WorkItemPriority string

const (
	// WorkItemPriorityLow marks low-urgency background work.
	WorkItemPriorityLow WorkItemPriority = "low"
	// WorkItemPriorityMedium is the default normal priority.
	WorkItemPriorityMedium WorkItemPriority = "medium"
	// WorkItemPriorityHigh highlights important near-term work.
	WorkItemPriorityHigh WorkItemPriority = "high"
	// WorkItemPriorityUrgent highlights immediate blockers or deadlines.
	WorkItemPriorityUrgent WorkItemPriority = "urgent"
)

// WorkItemScope controls which subset of workspace work items a query returns.
type WorkItemScope string

const (
	// WorkItemScopeMy returns items assigned to or created by the caller.
	WorkItemScopeMy WorkItemScope = "my"
	// WorkItemScopeInbox returns the caller's quick inbox captures.
	WorkItemScopeInbox WorkItemScope = "inbox"
	// WorkItemScopeAll returns all non-private workspace work items plus the caller's private items.
	WorkItemScopeAll WorkItemScope = "all"
)

// WorkItem represents a project task, personal task, or quick inbox capture.
type WorkItem struct {
	ParentID     id.WorkItemID
	Details      *WorkItemDetails
	ID           id.WorkItemID
	WorkspaceID  id.WorkspaceID
	ProjectID    id.ProjectID
	Title        string
	Description  string
	Status       WorkItemStatus
	Priority     WorkItemPriority
	AssigneeID   id.UserID
	DueDate      string
	PlannedDate  string
	PersonalOnly bool
	Tags         []string
	CreatedBy    id.UserID
	CompletedAt  *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// ListWorkItemsFilter filters workspace-scoped work item queries.
type ListWorkItemsFilter struct {
	WorkspaceID id.WorkspaceID
	ActorID     id.UserID
	ProjectID   *id.ProjectID
	Status      *WorkItemStatus
	Priority    *WorkItemPriority
	Scope       *WorkItemScope
	Query       *string
	Limit       int
	Offset      int
}

// WorkItemPage holds matching work items and total count.
type WorkItemPage struct {
	Items []WorkItem
	Total int64
}

// CreateWorkItemInput holds validated parameters for creating a work item.
type CreateWorkItemInput struct {
	Agent        *AgentWorkItemPatch
	ActorID      id.UserID
	WorkspaceID  id.WorkspaceID
	ProjectID    id.ProjectID
	Title        string
	Description  string
	Status       WorkItemStatus
	Priority     WorkItemPriority
	DueDate      string
	PlannedDate  string
	PersonalOnly bool
	Tags         []string
	IPAddr       string
}

// UpdateWorkItemInput holds partial patch fields for updating a work item.
type UpdateWorkItemInput struct {
	Agent            *AgentWorkItemPatch
	ActorID          id.UserID
	WorkspaceID      id.WorkspaceID
	WorkItemID       id.WorkItemID
	Title            *string
	Description      *string
	ProjectID        *id.ProjectID
	ClearProject     bool
	Status           *WorkItemStatus
	Priority         *WorkItemPriority
	DueDate          *string
	ClearDueDate     bool
	PlannedDate      *string
	ClearPlannedDate bool
	PersonalOnly     *bool
	Tags             *[]string
	IPAddr           string
}

// ProjectSourceKind classifies a repository, local directory, or running service bound to a project.
type ProjectSourceKind string

const (
	// ProjectSourceGitRepo links a remote Git repository URL.
	ProjectSourceGitRepo ProjectSourceKind = "git_repo"
	// ProjectSourceLocalDir links a local workstation directory path.
	ProjectSourceLocalDir ProjectSourceKind = "local_dir"
	// ProjectSourceService links a deployed container or service identifier.
	ProjectSourceService ProjectSourceKind = "service"
)

// ProjectSourceSyncState tracks known sync status for a project source.
type ProjectSourceSyncState string

const (
	// ProjectSourceSyncClean marks a clean, pushed workspace copy.
	ProjectSourceSyncClean ProjectSourceSyncState = "clean"
	// ProjectSourceSyncDirty marks uncommitted local edits.
	ProjectSourceSyncDirty ProjectSourceSyncState = "dirty"
	// ProjectSourceSyncAhead marks unpushed local commits.
	ProjectSourceSyncAhead ProjectSourceSyncState = "ahead"
	// ProjectSourceSyncBehind marks unpulled remote commits.
	ProjectSourceSyncBehind ProjectSourceSyncState = "behind"
	// ProjectSourceSyncUnknown marks an unverified sync state.
	ProjectSourceSyncUnknown ProjectSourceSyncState = "unknown"
)

// ProjectSource binds a Git repository, local directory, or service to a managed project.
type ProjectSource struct {
	ID                id.ProjectSourceID
	WorkspaceID       id.WorkspaceID
	ProjectID         id.ProjectID
	Kind              ProjectSourceKind
	Label             string
	Locator           string
	NormalizedLocator string
	Branch            string
	DeviceLabel       string
	SyncState         ProjectSourceSyncState
	CreatedBy         id.UserID
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// ImportCandidateInput carries a single raw import candidate submitted for duplicate detection.
type ImportCandidateInput struct {
	Kind        ProjectSourceKind
	Name        string
	Locator     string
	Branch      string
	DeviceLabel string
	Summary     string
}

// ImportCandidatePreview describes a deduplicated import candidate awaiting user confirmation.
type ImportCandidatePreview struct {
	Index                  int
	Kind                   ProjectSourceKind
	SuggestedName          string
	Locator                string
	NormalizedLocator      string
	Branch                 string
	DeviceLabel            string
	Summary                string
	SuggestedAction        string
	DuplicateOfProjectID   id.ProjectID
	DuplicateOfProjectName string
	DuplicateReason        string
}

// CommitProjectImportItem carries one user-confirmed import decision.
type CommitProjectImportItem struct {
	Action          string
	Kind            ProjectSourceKind
	Name            string
	Locator         string
	Branch          string
	DeviceLabel     string
	Summary         string
	TargetProjectID id.ProjectID
}

// CommitProjectImportResult reports the outcome of one committed import item.
type CommitProjectImportResult struct {
	Action      string
	ProjectID   id.ProjectID
	ProjectName string
	SourceID    id.ProjectSourceID
	Locator     string
}

// CommitProjectImportSummary aggregates outcomes of a batch import commit.
type CommitProjectImportSummary struct {
	Results      []CommitProjectImportResult
	CreatedCount int
	MergedCount  int
	SkippedCount int
}

// ResearchCarryOver carries a summarized idea research report into project memory during conversion.
type ResearchCarryOver struct {
	ReportID     string
	Topic        string
	Summary      string
	MarkdownBody string
	StopReason   string
	SourceCount  int
}

// TimelineRecord carries timeline event attributes to be committed inside the same transaction.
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

// AuditRecord carries security audit attributes to be committed inside the same transaction.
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

// AccessChecker defines the minimal authorization interface required by projects.
type AccessChecker interface {
	CanReadWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
	CanWriteWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
}

// ProjectVisibilityChecker optionally enforces project-level visibility and RBAC rules.
type ProjectVisibilityChecker interface {
	CanViewProject(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID, visibility string, createdBy id.UserID) (bool, error)
}

// Store defines the persistence boundary owned by the projects domain.
type Store interface {
	Tx
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Tx defines transactional operations for ideas, projects, and atomic side-effect hooks.
type Tx interface {
	DocumentQueries
	PlanQueries
	EnvironmentQueries
	CreateIdea(ctx context.Context, idea Idea) (Idea, error)
	GetIdea(ctx context.Context, workspaceID id.WorkspaceID, ideaID id.IdeaID) (Idea, error)
	LockIdeaForConversion(ctx context.Context, workspaceID id.WorkspaceID, ideaID id.IdeaID) (Idea, error)
	UpdateIdea(ctx context.Context, idea Idea) (Idea, error)
	LinkIdeaToProject(ctx context.Context, workspaceID id.WorkspaceID, ideaID id.IdeaID, projectID id.ProjectID) (Idea, error)
	ListIdeas(ctx context.Context, filter ListIdeasFilter) ([]Idea, int64, error)

	ListIdeaCategories(ctx context.Context, workspaceID id.WorkspaceID) ([]IdeaCategory, error)
	GetIdeaCategory(ctx context.Context, workspaceID id.WorkspaceID, categoryID id.CategoryID) (IdeaCategory, error)
	GetIdeaCategoryByName(ctx context.Context, workspaceID id.WorkspaceID, name string) (IdeaCategory, error)
	CreateIdeaCategory(ctx context.Context, cat IdeaCategory) (IdeaCategory, error)
	UpdateIdeaCategory(ctx context.Context, cat IdeaCategory) (IdeaCategory, error)
	SyncIdeasCategoryName(ctx context.Context, workspaceID id.WorkspaceID, categoryID id.CategoryID, name string) error
	ClearIdeasCategory(ctx context.Context, workspaceID id.WorkspaceID, categoryID id.CategoryID) error
	DeleteIdeaCategory(ctx context.Context, workspaceID id.WorkspaceID, categoryID id.CategoryID) (int64, error)

	CreateProject(ctx context.Context, project Project) (Project, error)
	GetProject(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) (Project, error)
	UpdateProject(ctx context.Context, project Project) (Project, error)
	ListProjects(ctx context.Context, filter ListProjectsFilter) ([]Project, int64, error)

	InsertProjectMemory(ctx context.Context, mem ProjectMemory) (ProjectMemory, error)
	ListProjectMemories(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]ProjectMemory, error)
	LoadIdeaResearchCarryOvers(ctx context.Context, workspaceID id.WorkspaceID, ideaID id.IdeaID) ([]ResearchCarryOver, error)

	CanParentWorkItem(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, childID, parentID id.WorkItemID) (bool, error)
	DetachWorkItemChildren(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, parentID id.WorkItemID) error
	CreateWorkItem(ctx context.Context, item WorkItem) (WorkItem, error)
	GetWorkItem(ctx context.Context, workspaceID id.WorkspaceID, workItemID id.WorkItemID) (WorkItem, error)
	UpdateWorkItem(ctx context.Context, item WorkItem) (WorkItem, error)
	DeleteWorkItem(ctx context.Context, workspaceID id.WorkspaceID, workItemID id.WorkItemID) (int64, error)
	ListWorkItems(ctx context.Context, filter ListWorkItemsFilter) ([]WorkItem, int64, error)

	UpsertProjectSource(ctx context.Context, src ProjectSource) (ProjectSource, error)
	ListProjectSources(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]ProjectSource, error)
	ListWorkspaceProjectSources(ctx context.Context, workspaceID id.WorkspaceID) ([]ProjectSource, error)

	RecordTimeline(ctx context.Context, rec TimelineRecord) error
	RecordAudit(ctx context.Context, rec AuditRecord) error
}
