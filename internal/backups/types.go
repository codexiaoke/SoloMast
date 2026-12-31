// Package backups owns redacted workspace/project snapshot archive export,
// SHA-256 integrity verification, non-destructive restore dry-run previews,
// and scheduled backup policy management (PRD §8.5).
package backups

import (
	"context"
	"errors"
	"io"
	"time"

	"solomast/internal/platform/id"
)

// Sentinel persistence errors mapped by Service.
var (
	ErrNotFound = errors.New("backups: not found")
)

// Scope defines whether a snapshot captures an entire workspace or one project.
type Scope string

// Supported backup scopes.
const (
	ScopeWorkspace Scope = "workspace"
	ScopeProject   Scope = "project"
)

// Status reflects the current integrity state of a backup archive on disk.
type Status string

// Supported backup archive states.
const (
	StatusReady     Status = "ready"
	StatusVerified  Status = "verified"
	StatusCorrupted Status = "corrupted"
)

// AllowedSections lists the exportable workspace/project sections (always redacted; plaintext secrets are never exported).
var AllowedSections = []string{
	"projects",
	"work_items",
	"documents",
	"ideas",
	"feedback",
	"errors",
	"distributions",
}

// Manifest is embedded as manifest.json inside every .tar.gz archive and stored in PostgreSQL.
type Manifest struct {
	FormatVersion string         `json:"formatVersion"`
	BackupID      string         `json:"backupId"`
	WorkspaceID   string         `json:"workspaceId"`
	Scope         Scope          `json:"scope"`
	ProjectID     string         `json:"projectId,omitempty"`
	Redacted      bool           `json:"redacted"`
	CreatedAt     time.Time      `json:"createdAt"`
	SectionCounts map[string]int `json:"sectionCounts"`
}

// Snapshot represents one stored workspace or project backup archive.
type Snapshot struct {
	ID               string
	WorkspaceID      id.WorkspaceID
	Scope            Scope
	ProjectID        *id.ProjectID
	Label            string
	IncludedSections []string
	Status           Status
	SizeBytes        int64
	SHA256           string
	StorageRelPath   string
	Manifest         Manifest
	VerifiedAt       *time.Time
	CreatedBy        id.UserID
	CreatedAt        time.Time
}

// Schedule holds a workspace's recurring backup retention and section policy.
type Schedule struct {
	ID               string
	WorkspaceID      id.WorkspaceID
	Enabled          bool
	IntervalHours    int32
	RetentionCount   int32
	IncludedSections []string
	LastRunAt        *time.Time
	NextRunAt        *time.Time
	UpdatedAt        time.Time
}

// CreateSnapshotInput specifies the scope and sections to bundle into a backup archive.
type CreateSnapshotInput struct {
	Scope            Scope
	ProjectID        *id.ProjectID
	Label            string
	IncludedSections []string
}

// UpdateScheduleInput updates recurring workspace backup settings.
type UpdateScheduleInput struct {
	Enabled          *bool
	IntervalHours    *int32
	RetentionCount   *int32
	IncludedSections []string
}

// VerifyResult reports the outcome of a live SHA-256 and archive structure verification.
type VerifyResult struct {
	Snapshot       Snapshot
	Valid          bool
	ComputedSHA256 string
	ErrorMessage   string
}

// RestoreSectionPreview compares archive records against live counts for one section.
type RestoreSectionPreview struct {
	Section      string
	ArchiveCount int
	LiveCount    int
}

// RestorePreview describes what restoring an archive would impact without modifying live data.
type RestorePreview struct {
	BackupID      string
	IntegrityOK   bool
	Scope         Scope
	Redacted      bool
	Sections      []RestoreSectionPreview
	Warnings      []string
	ArchiveSHA256 string
}

// SectionExport holds one redacted section's JSON payload and record count.
type SectionExport struct {
	Count int
	Rows  []map[string]any
}

// ExportPayload maps section names to redacted JSON rows provided by the composition root.
type ExportPayload map[string]SectionExport

// SnapshotDataProvider reads redacted rows for the requested workspace/project sections.
// Keeping this as a callback prevents internal/backups from importing other domain pgstores.
type SnapshotDataProvider func(ctx context.Context, workspaceID id.WorkspaceID, projectID *id.ProjectID, sections []string) (ExportPayload, error)

// AccessChecker verifies workspace access.
type AccessChecker interface {
	CanReadWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
	CanWriteWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
}

// ArchiveStorage manages deterministic .tar.gz archives on local disk.
type ArchiveStorage interface {
	WriteArchive(relPath string, manifest Manifest, sections ExportPayload) (sizeBytes int64, sha256Hex string, err error)
	VerifyArchive(relPath, expectedSHA256 string) (valid bool, computedSHA256 string, manifest Manifest, errMsg string)
	OpenArchive(relPath string) (io.ReadCloser, int64, error)
	DeleteArchive(relPath string) error
}

// Store persists backup snapshots and schedules in PostgreSQL.
type Store interface {
	ListSnapshots(ctx context.Context, workspaceID id.WorkspaceID) ([]Snapshot, error)
	GetSnapshot(ctx context.Context, workspaceID id.WorkspaceID, backupID string) (Snapshot, error)
	InsertSnapshot(ctx context.Context, snap Snapshot, manifestJSON []byte) (Snapshot, error)
	UpdateSnapshotVerification(ctx context.Context, workspaceID id.WorkspaceID, backupID string, status Status, verifiedAt *time.Time) (Snapshot, error)
	DeleteSnapshot(ctx context.Context, workspaceID id.WorkspaceID, backupID string) error
	GetSchedule(ctx context.Context, workspaceID id.WorkspaceID) (Schedule, error)
	UpsertSchedule(ctx context.Context, sched Schedule) (Schedule, error)
}
