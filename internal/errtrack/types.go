// Package errtrack implements the self-hosted application error tracking center
// (PRD §2.6): per-project ingest keys, server-side PII/secret scrubbing,
// fingerprint grouping, regression detection, and project task conversion.
package errtrack

import (
	"context"
	"errors"
	"time"

	"solomast/internal/platform/id"
)

// Level classifies error severity.
type Level string

const (
	// LevelFatal denotes unrecoverable crashes or panics.
	LevelFatal Level = "fatal"
	// LevelError denotes handled or unhandled runtime errors.
	LevelError Level = "error"
	// LevelWarning denotes degraded behavior or elevated failure warnings.
	LevelWarning Level = "warning"
)

// Platform identifies the client or runtime source reporting an error.
type Platform string

const (
	// PlatformWeb marks browser frontend JavaScript or resource errors.
	PlatformWeb Platform = "web"
	// PlatformBackend marks server-side API or worker exceptions.
	PlatformBackend Platform = "backend"
	// PlatformElectron marks desktop main or renderer crashes.
	PlatformElectron Platform = "electron"
	// PlatformAndroid marks Android mobile application errors.
	PlatformAndroid Platform = "android"
	// PlatformIOS marks iOS mobile application errors.
	PlatformIOS Platform = "ios"
	// PlatformGo marks Go binaries or services.
	PlatformGo Platform = "go"
	// PlatformCLI marks command-line tool failures.
	PlatformCLI Platform = "cli"
	// PlatformUpdater marks application updater download/install failures.
	PlatformUpdater Platform = "updater"
	// PlatformOther marks custom or unclassified runtimes.
	PlatformOther Platform = "other"
)

// Status tracks the triage lifecycle of an aggregated error issue.
type Status string

const (
	// StatusOpen denotes a newly discovered unresolved issue.
	StatusOpen Status = "open"
	// StatusInProgress denotes an issue actively under investigation.
	StatusInProgress Status = "in_progress"
	// StatusResolved denotes an issue fixed in a release.
	StatusResolved Status = "resolved"
	// StatusIgnored denotes an issue intentionally muted.
	StatusIgnored Status = "ignored"
	// StatusRegressed denotes a previously resolved issue that recurred in a newer release.
	StatusRegressed Status = "regressed"
)

var (
	// ErrNotFound signals a missing source or issue record.
	ErrNotFound = errors.New("error tracking resource not found")
	// ErrProjectNotFound signals a referenced project does not exist in the workspace.
	ErrProjectNotFound = errors.New("project not found in workspace")
	// ErrQuotaExceeded signals a project's daily error ingestion cap was reached.
	ErrQuotaExceeded = errors.New("daily error event quota exceeded")
)

// Source configures per-project error ingestion, daily quota, and notification preferences.
type Source struct {
	ID                 string
	WorkspaceID        id.WorkspaceID
	ProjectID          id.ProjectID
	ProjectName        string
	ProjectSlug        string
	Enabled            bool
	IngestKeyPrefix    string
	DailyLimit         int32
	RetentionDays      int32
	SampleRate         float64
	NotifyOnNew        bool
	NotifyOnRegression bool
	AllowedOrigins     []string
	EventsToday        int32
	DroppedToday       int32
	QuotaDate          time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// UpsertSourceInput configures or updates a project's error tracking source.
type UpsertSourceInput struct {
	WorkspaceID        id.WorkspaceID
	ProjectID          id.ProjectID
	ActorID            id.UserID
	Enabled            bool
	DailyLimit         int32
	RetentionDays      int32
	SampleRate         float64
	NotifyOnNew        bool
	NotifyOnRegression bool
	AllowedOrigins     []string
}

// UpsertSourceResult returns the saved source and, on initial creation, the one-time raw ingest key.
type UpsertSourceResult struct {
	Source    Source
	IngestKey string
}

// Issue represents an aggregated group of identical error occurrences.
type Issue struct {
	ID                 string
	WorkspaceID        id.WorkspaceID
	ProjectID          id.ProjectID
	ProjectName        string
	ProjectSlug        string
	Fingerprint        string
	ShortCode          string
	ExceptionType      string
	Title              string
	Culprit            string
	Level              Level
	Platform           Platform
	Environment        string
	Status             Status
	IsTest             bool
	EventCount         int64
	AffectedUsersKnown bool
	AffectedUsersCount int64
	FirstRelease       string
	LastRelease        string
	ResolvedRelease    string
	LinkedWorkItemID   *id.WorkItemID
	LinkedCommit       string
	Notes              string
	FirstSeenAt        time.Time
	LastSeenAt         time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// Event represents a single sanitized error occurrence belonging to an Issue.
type Event struct {
	ID             string
	WorkspaceID    id.WorkspaceID
	ProjectID      id.ProjectID
	IssueID        string
	ClientEventID  string
	ExceptionType  string
	Message        string
	StackTrace     string
	Level          Level
	Platform       Platform
	Environment    string
	ReleaseVersion string
	Channel        string
	UserHash       string
	Tags           map[string]string
	Context        map[string]any
	IsTest         bool
	OccurredAt     time.Time
	ReceivedAt     time.Time
}

// IssueDetail pairs an aggregated Issue with its most recent sanitized Event occurrences.
type IssueDetail struct {
	Issue  Issue
	Events []Event
}

// SummaryStats aggregates high-level workspace error health metrics (excluding test events).
type SummaryStats struct {
	OpenCount      int64
	RegressedCount int64
	Events24h      int64
	DroppedToday   int64
}

// IssuePage bundles paginated issues alongside workspace summary metrics.
type IssuePage struct {
	Items  []Issue
	Total  int64
	Limit  int
	Offset int
	Stats  SummaryStats
}

// ListIssuesFilter narrows issue queries inside a workspace.
type ListIssuesFilter struct {
	WorkspaceID id.WorkspaceID
	ProjectID   *id.ProjectID
	Status      *Status
	Level       *Level
	Platform    *Platform
	Environment string
	Release     string
	Query       string
	IncludeTest bool
	Limit       int
	Offset      int
}

// IngestInput carries a raw error report submitted via HTTP API or SDK.
type IngestInput struct {
	IngestKey      string
	RequestOrigin  string
	ClientEventID  string
	ExceptionType  string
	Message        string
	StackTrace     string
	Culprit        string
	Level          Level
	Platform       Platform
	Environment    string
	ReleaseVersion string
	Channel        string
	UserID         string
	Tags           map[string]string
	Context        map[string]any
	OccurredAt     *time.Time
	IsTest         bool
}

// IngestResult reports the grouped issue and whether the event was deduplicated or triggered an alert.
type IngestResult struct {
	EventID      string
	IssueID      string
	ShortCode    string
	Deduplicated bool
	IsNewIssue   bool
	Regressed    bool
}

// UpdateIssueInput carries mutable triage fields for an error issue.
type UpdateIssueInput struct {
	WorkspaceID     id.WorkspaceID
	ActorID         id.UserID
	IssueID         string
	Status          *Status
	ResolvedRelease *string
	LinkedCommit    *string
	Notes           *string
}

// ConvertTaskInput converts an error issue into a linked project work item.
type ConvertTaskInput struct {
	WorkspaceID id.WorkspaceID
	ActorID     id.UserID
	IssueID     string
	Priority    string
}

// AccessChecker validates workspace read/write permissions.
type AccessChecker interface {
	CanReadWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
	CanWriteWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
}

// ProjectTaskCreator creates a work item inside the projects domain without cross-pgstore coupling.
type ProjectTaskCreator interface {
	CreateProjectTask(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, actorID id.UserID, title, description, priority string) (id.WorkItemID, error)
}

// AlertEvent describes a new or regressed error issue for the notification bridge.
type AlertEvent struct {
	WorkspaceID id.WorkspaceID
	ProjectName string
	Issue       Issue
	Regressed   bool
}

// AlertHook is invoked after a new or regressed production error commits.
type AlertHook func(ctx context.Context, ev AlertEvent)

// Store defines PostgreSQL persistence required by the errtrack domain service.
type Store interface {
	ListSources(ctx context.Context, workspaceID id.WorkspaceID) ([]Source, error)
	GetSourceByProject(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) (Source, error)
	GetSourceByKeyHash(ctx context.Context, keyHash string) (Source, error)
	UpsertSource(ctx context.Context, src Source, keyHash string, actorID id.UserID) (Source, bool, error)
	RotateSourceKey(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, keyHash, keyPrefix string, actorID id.UserID) (Source, error)

	IngestTx(ctx context.Context, src Source, event Event, issue Issue) (IngestResult, Issue, error)

	ListIssues(ctx context.Context, filter ListIssuesFilter) ([]Issue, int64, SummaryStats, error)
	GetIssue(ctx context.Context, workspaceID id.WorkspaceID, issueID string) (Issue, error)
	ListIssueEvents(ctx context.Context, workspaceID id.WorkspaceID, issueID string, limit int) ([]Event, error)
	UpdateIssue(ctx context.Context, issue Issue, actorID id.UserID) (Issue, error)
	LinkWorkItem(ctx context.Context, workspaceID id.WorkspaceID, issueID string, workItemID id.WorkItemID, nextStatus Status, actorID id.UserID) (Issue, error)
	DeleteIssue(ctx context.Context, workspaceID id.WorkspaceID, issueID string, actorID id.UserID) error
}
