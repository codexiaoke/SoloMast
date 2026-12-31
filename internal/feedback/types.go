// Package feedback owns project feedback portals, workspace triage, and anonymous tracking.
package feedback

import (
	"context"
	"time"

	"solomast/internal/platform/id"
)

// Category classifies the nature of a user report or suggestion.
type Category string

const (
	// CategoryBug represents a defect or broken behavior.
	CategoryBug Category = "bug"
	// CategoryFeature represents a product capability request.
	CategoryFeature Category = "feature"
	// CategoryUX represents usability or visual polish feedback.
	CategoryUX Category = "ux"
	// CategoryOther represents general questions or uncategorized notes.
	CategoryOther Category = "other"
)

// Source records which ingestion channel produced a feedback entry.
type Source string

const (
	// SourcePublicPortal indicates an anonymous visitor submission.
	SourcePublicPortal Source = "public_portal"
	// SourceManual indicates a developer-recorded entry from chat, email, or interviews.
	SourceManual Source = "manual"
	// SourceOpenAPI indicates an automated submission via API.
	SourceOpenAPI Source = "open_api"
)

// Status tracks the external and internal lifecycle of a feedback entry.
type Status string

const (
	// StatusTriage marks newly received feedback awaiting review.
	StatusTriage Status = "triage"
	// StatusPlanned marks feedback accepted for an upcoming iteration.
	StatusPlanned Status = "planned"
	// StatusInProgress marks feedback actively being implemented.
	StatusInProgress Status = "in_progress"
	// StatusShipped marks feedback released in a shipped version.
	StatusShipped Status = "shipped"
	// StatusClosed marks feedback declined or resolved without release.
	StatusClosed Status = "closed"
	// StatusDuplicate marks feedback merged into another canonical item.
	StatusDuplicate Status = "duplicate"
)

// Portal configures a project's opt-in public feedback page.
type Portal struct {
	ID               string
	WorkspaceID      id.WorkspaceID
	ProjectID        id.ProjectID
	ProjectName      string
	ProjectSlug      string
	Slug             string
	Enabled          bool
	DisplayName      string
	WelcomeMessage   string
	AccentColor      string
	AllowPublicBoard bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// Item represents a workspace-visible feedback record, including private triage fields.
type Item struct {
	ID               string
	WorkspaceID      id.WorkspaceID
	ProjectID        id.ProjectID
	ProjectName      string
	ProjectSlug      string
	TrackingCode     string
	Category         Category
	Source           Source
	Status           Status
	IsPublic         bool
	Title            string
	Detail           string
	ReporterName     string
	ReporterContact  string
	AppVersion       string
	PublicReply      string
	InternalNotes    string
	LinkedWorkItemID *id.WorkItemID
	MergedIntoID     *string
	ShippedVersion   string
	UpvoteCount      int32
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// PublicItem exposes only explicitly published roadmap fields to anonymous visitors.
type PublicItem struct {
	ID             string
	TrackingCode   string
	Category       Category
	Status         Status
	Title          string
	Detail         string
	AppVersion     string
	PublicReply    string
	ShippedVersion string
	UpvoteCount    int32
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// PublicPortal bundles portal branding with its published roadmap items.
type PublicPortal struct {
	Slug             string
	DisplayName      string
	WelcomeMessage   string
	AccentColor      string
	AllowPublicBoard bool
	Items            []PublicItem
}

// TrackedItem shows one submitter's own report and its effective progress,
// following merged_into_id without exposing another submitter's private text.
type TrackedItem struct {
	TrackingCode   string
	Category       Category
	Status         Status
	Title          string
	Detail         string
	AppVersion     string
	PublicReply    string
	ShippedVersion string
	Merged         bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// SubmitPublicResult returns the newly created private submission and its one-time tracking secret.
type SubmitPublicResult struct {
	Item          TrackedItem
	TrackingToken string
}

// UpvoteResult reports the updated public vote count after toggling a vote.
type UpvoteResult struct {
	UpvoteCount int32
	Upvoted     bool
}

// ItemPage paginates workspace feedback records.
type ItemPage struct {
	Items  []Item
	Total  int64
	Limit  int
	Offset int
}

// ListFilter scopes workspace feedback queries before pagination.
type ListFilter struct {
	WorkspaceID id.WorkspaceID
	ProjectID   *id.ProjectID
	Status      *Status
	Category    *Category
	Source      *Source
	Query       string
	Limit       int
	Offset      int
}

// UpsertPortalInput configures a project's public feedback portal.
type UpsertPortalInput struct {
	WorkspaceID      id.WorkspaceID
	ProjectID        id.ProjectID
	ActorID          id.UserID
	Slug             string
	Enabled          bool
	DisplayName      string
	WelcomeMessage   string
	AccentColor      string
	AllowPublicBoard bool
}

// CreateItemInput records a manual or API-originated feedback entry inside a workspace.
type CreateItemInput struct {
	WorkspaceID     id.WorkspaceID
	ProjectID       id.ProjectID
	ActorID         id.UserID
	Category        Category
	Source          Source
	Title           string
	Detail          string
	ReporterName    string
	ReporterContact string
	AppVersion      string
	IsPublic        bool
	PublicReply     string
	InternalNotes   string
}

// UpdateItemInput applies partial triage updates to a feedback entry.
type UpdateItemInput struct {
	WorkspaceID    id.WorkspaceID
	ActorID        id.UserID
	FeedbackID     string
	Category       *Category
	Status         *Status
	IsPublic       *bool
	PublicReply    *string
	InternalNotes  *string
	ShippedVersion *string
	MergedIntoID   *string
	ClearMerge     bool
}

// SubmitPublicInput captures an anonymous submission from a public portal.
type SubmitPublicInput struct {
	PortalSlug      string
	Category        Category
	Title           string
	Detail          string
	ReporterName    string
	ReporterContact string
	AppVersion      string
}

// ConvertTaskInput configures converting a feedback entry into a project work item.
type ConvertTaskInput struct {
	WorkspaceID id.WorkspaceID
	ActorID     id.UserID
	FeedbackID  string
	Priority    string
}

// AccessChecker verifies workspace permissions without importing the access package.
type AccessChecker interface {
	CanReadWorkspace(ctx context.Context, userID id.UserID, workspaceID id.WorkspaceID) error
	CanWriteWorkspace(ctx context.Context, userID id.UserID, workspaceID id.WorkspaceID) error
}

// ProjectTaskCreator bridges feedback-to-task conversion into the projects domain.
type ProjectTaskCreator interface {
	CreateProjectTask(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, actorID id.UserID, title, description, priority string) (id.WorkItemID, error)
}

// Store persists feedback portals, items, and votes.
type Store interface {
	ListPortals(ctx context.Context, workspaceID id.WorkspaceID) ([]Portal, error)
	UpsertPortal(ctx context.Context, portal Portal, actorID id.UserID) (Portal, error)
	PortalBySlug(ctx context.Context, slug string) (Portal, error)

	ListItems(ctx context.Context, filter ListFilter) ([]Item, int64, error)
	GetItem(ctx context.Context, workspaceID id.WorkspaceID, feedbackID string) (Item, error)
	CreateItem(ctx context.Context, item Item, tokenHash string, actorID *id.UserID) (Item, error)
	UpdateItem(ctx context.Context, item Item, actorID id.UserID) (Item, error)
	LinkWorkItem(ctx context.Context, workspaceID id.WorkspaceID, feedbackID string, workItemID id.WorkItemID, status Status, publicReply string, actorID id.UserID) (Item, error)
	DeleteItem(ctx context.Context, workspaceID id.WorkspaceID, feedbackID string, actorID id.UserID) error

	ListPublicItems(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, limit int) ([]PublicItem, error)
	GetItemByTokenHash(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, tokenHash string) (Item, *Item, error)
	ToggleUpvote(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, feedbackID, voterHash string) (UpvoteResult, error)
}
