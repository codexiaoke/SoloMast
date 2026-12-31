// Package logcenter owns structured log ingestion, server-side secret redaction,
// retention policy management, and multi-dimensional log search (PRD §7.9).
package logcenter

import (
	"context"
	"errors"
	"time"

	"solomast/internal/platform/id"
)

// Sentinel persistence errors mapped by Service.
var (
	ErrNotFound = errors.New("logcenter: not found")
)

// Level represents standard structured log severity.
type Level string

// Supported structured log levels.
const (
	LevelDebug Level = "debug"
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
	LevelFatal Level = "fatal"
)

// Source holds per-project log ingest credentials and retention/quota policy.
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
	EventsToday     int32
	DroppedToday    int32
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// SourceWithKey is returned once when provisioning or rotating a log ingest key.
type SourceWithKey struct {
	Source    Source
	IngestKey string
}

// UpdateSourceInput updates mutable log source settings.
type UpdateSourceInput struct {
	Enabled       *bool
	DailyLimit    *int32
	RetentionDays *int32
}

// IngestEntryInput represents one log record submitted by an external service or agent.
type IngestEntryInput struct {
	Environment    string
	Service        string
	Level          Level
	Message        string
	TraceID        string
	ReleaseVersion string
	Attrs          map[string]any
	OccurredAt     *time.Time
}

// IngestBatchResult summarizes how many log records were accepted vs dropped.
type IngestBatchResult struct {
	Accepted int
	Dropped  int
	Redacted int
}

// Entry represents a persisted, redacted structured log record.
type Entry struct {
	ID             string
	WorkspaceID    id.WorkspaceID
	ProjectID      id.ProjectID
	ProjectName    string
	Environment    string
	Service        string
	Level          Level
	Message        string
	TraceID        string
	ReleaseVersion string
	Attrs          map[string]any
	Redacted       bool
	OccurredAt     time.Time
	ReceivedAt     time.Time
}

// QueryFilter controls log search dimensions and pagination.
type QueryFilter struct {
	ProjectID   *id.ProjectID
	Level       string
	Environment string
	Service     string
	TraceID     string
	Query       string
	Limit       int
	Offset      int
}

// LevelCounts holds severity counts for the active workspace query window.
type LevelCounts struct {
	Debug int64
	Info  int64
	Warn  int64
	Error int64
	Fatal int64
}

// QueryResult wraps paginated log entries and severity totals.
type QueryResult struct {
	Items  []Entry
	Total  int64
	Counts LevelCounts
	Limit  int
	Offset int
}

// ProjectBrief is a lightweight project projection.
type ProjectBrief struct {
	ID   id.ProjectID
	Name string
	Slug string
}

// EntryRecord is the sanitized record persisted to PostgreSQL.
type EntryRecord struct {
	ID             string
	WorkspaceID    id.WorkspaceID
	ProjectID      id.ProjectID
	SourceID       string
	Environment    string
	Service        string
	Level          Level
	Message        string
	TraceID        string
	ReleaseVersion string
	AttrsJSON      []byte
	Redacted       bool
	OccurredAt     time.Time
}

// AccessChecker verifies workspace access.
type AccessChecker interface {
	CanReadWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
	CanWriteWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
}

// Store persists log sources and structured log records.
type Store interface {
	GetProjectBrief(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) (ProjectBrief, error)
	ListSources(ctx context.Context, workspaceID id.WorkspaceID) ([]Source, error)
	GetSourceByProject(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) (Source, error)
	GetSourceByKeyHash(ctx context.Context, keyHash string) (Source, error)
	UpsertSource(ctx context.Context, src Source, keyHash string) (Source, error)
	UpdateSourceConfig(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, in UpdateSourceInput) (Source, error)
	RotateSourceKey(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, keyHash, keyPrefix string) (Source, error)
	InsertBatch(ctx context.Context, sourceID string, records []EntryRecord, droppedCount int32) error
	QueryLogs(ctx context.Context, workspaceID id.WorkspaceID, filter QueryFilter) (QueryResult, error)
}
