// Package analytics owns cookie-free product telemetry ingestion, cross-project
// activity overviews, and per-version adoption and health dashboards (PRD §2.5).
package analytics

import (
	"context"
	"errors"
	"time"

	"solomast/internal/platform/id"
)

// Sentinel persistence errors mapped by Service.
var (
	ErrNotFound = errors.New("analytics: not found")
)

// Platform classifies the runtime environment emitting telemetry events.
type Platform string

// Supported telemetry platforms.
const (
	PlatformWeb     Platform = "web"
	PlatformMacOS   Platform = "macos"
	PlatformWindows Platform = "windows"
	PlatformLinux   Platform = "linux"
	PlatformIOS     Platform = "ios"
	PlatformAndroid Platform = "android"
	PlatformCLI     Platform = "cli"
	PlatformOther   Platform = "other"
)

// Source holds per-project telemetry ingest credentials and rate/origin policy.
type Source struct {
	ID              string
	WorkspaceID     id.WorkspaceID
	ProjectID       id.ProjectID
	ProjectName     string
	ProjectSlug     string
	Enabled         bool
	IngestKeyPrefix string
	DailyLimit      int32
	RetentionDays   int32
	AllowedOrigins  []string
	EventsToday     int32
	DroppedToday    int32
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// SourceWithKey is returned once when provisioning or rotating a telemetry key.
type SourceWithKey struct {
	Source    Source
	IngestKey string
}

// UpdateSourceInput updates a project's telemetry source configuration.
type UpdateSourceInput struct {
	Enabled        *bool
	DailyLimit     *int32
	RetentionDays  *int32
	AllowedOrigins []string
}

// IngestInput is a cookie-free telemetry event submitted by an external app or SDK.
type IngestInput struct {
	EventName      string
	DistinctID     string
	SessionID      string
	ReleaseVersion string
	Channel        string
	Platform       Platform
	OSVersion      string
	Path           string
	Props          map[string]any
	OccurredAt     *time.Time
}

// IngestResult summarizes the ingestion outcome for the caller.
type IngestResult struct {
	Accepted bool
	EventID  string
	Reason   string
}

// ProjectHealthCounts carries optional cross-domain error and feedback totals.
type ProjectHealthCounts struct {
	OpenErrors   int64
	OpenFeedback int64
}

// ProjectOverviewRow summarizes one project's adoption and connection state.
type ProjectOverviewRow struct {
	ProjectID      id.ProjectID
	ProjectName    string
	ProjectSlug    string
	Connected      bool
	Enabled        bool
	DAU            int64
	WAU            int64
	EventsInPeriod int64
	EventsToday    int32
	DroppedToday   int32
	LatestVersion  string
	OpenErrors     int64
	OpenFeedback   int64
}

// OverviewSummary aggregates cross-project telemetry across a workspace.
type OverviewSummary struct {
	Days              int
	TotalProjects     int
	ConnectedProjects int
	TotalDAU          int64
	TotalWAU          int64
	TotalEvents       int64
	Projects          []ProjectOverviewRow
}

// DailyPoint represents one UTC day's active users and event volume.
type DailyPoint struct {
	Day         string
	ActiveUsers int64
	Events      int64
}

// VersionHealthRow reports adoption share for a specific release version.
type VersionHealthRow struct {
	Version      string
	Channel      string
	ActiveUsers  int64
	Events       int64
	SharePercent float64
	LastSeenAt   time.Time
}

// BreakdownItem is a generic count row for platforms, events, or paths.
type BreakdownItem struct {
	Key    string
	Events int64
	Users  int64
}

// ProjectSummary contains detailed trends and breakdowns for one project.
type ProjectSummary struct {
	ProjectID    id.ProjectID
	ProjectName  string
	Connected    bool
	Days         int
	DAU          int64
	WAU          int64
	TotalEvents  int64
	OpenErrors   int64
	OpenFeedback int64
	Daily        []DailyPoint
	Versions     []VersionHealthRow
	Platforms    []BreakdownItem
	TopEvents    []BreakdownItem
	TopPaths     []BreakdownItem
}

// AccessChecker verifies workspace and project access.
type AccessChecker interface {
	CanReadWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
	CanWriteWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
}

// HealthLinkProvider optionally supplies open error and feedback counts per project.
type HealthLinkProvider func(ctx context.Context, workspaceID id.WorkspaceID) (map[id.ProjectID]ProjectHealthCounts, error)

// ProjectBrief is a lightweight project projection for overview assembly.
type ProjectBrief struct {
	ID   id.ProjectID
	Name string
	Slug string
}

// Store persists analytics sources and queries aggregated telemetry.
type Store interface {
	ListWorkspaceProjects(ctx context.Context, workspaceID id.WorkspaceID) ([]ProjectBrief, error)
	GetProjectBrief(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) (ProjectBrief, error)
	ListSources(ctx context.Context, workspaceID id.WorkspaceID) ([]Source, error)
	GetSourceByProject(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) (Source, error)
	GetSourceByKeyHash(ctx context.Context, keyHash string) (Source, error)
	UpsertSource(ctx context.Context, src Source, keyHash string) (Source, error)
	UpdateSourceConfig(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, in UpdateSourceInput) (Source, error)
	RotateSourceKey(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, keyHash, keyPrefix string) (Source, error)
	RecordDropped(ctx context.Context, sourceID string, now time.Time) error
	InsertEvent(ctx context.Context, ev EventRecord, now time.Time) error
	QueryWorkspaceStats(ctx context.Context, workspaceID id.WorkspaceID, since time.Time, daySince time.Time, weekSince time.Time) (WorkspaceStats, error)
	QueryProjectSummary(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, since time.Time, daySince time.Time, weekSince time.Time) (ProjectStatsRaw, error)
}

// EventRecord is the sanitized, privacy-hashed event persisted to PostgreSQL.
type EventRecord struct {
	ID             string
	WorkspaceID    id.WorkspaceID
	ProjectID      id.ProjectID
	SourceID       string
	EventName      string
	DistinctHash   string
	SessionHash    string
	ReleaseVersion string
	Channel        string
	Platform       Platform
	OSVersion      string
	Path           string
	PropsJSON      []byte
	OccurredAt     time.Time
}

// ProjectStatRow holds SQL aggregates for one project.
type ProjectStatRow struct {
	ProjectID      id.ProjectID
	DAU            int64
	WAU            int64
	EventsInPeriod int64
	LatestVersion  string
}

// WorkspaceStats holds aggregated telemetry across all projects in a workspace.
type WorkspaceStats struct {
	TotalDAU    int64
	TotalWAU    int64
	TotalEvents int64
	ByProject   map[id.ProjectID]ProjectStatRow
}

// ProjectStatsRaw holds raw SQL aggregates for a single project's dashboard.
type ProjectStatsRaw struct {
	DAU         int64
	WAU         int64
	TotalEvents int64
	Daily       []DailyPoint
	Versions    []VersionHealthRow
	Platforms   []BreakdownItem
	TopEvents   []BreakdownItem
	TopPaths    []BreakdownItem
}
