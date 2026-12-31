// Package artifacts owns application distribution portals, multi-platform release
// binaries, deterministic rollout policies, circuit-breaking, and auto-update checks.
package artifacts

import (
	"context"
	"errors"
	"io"
	"time"

	"solomast/internal/platform/id"
)

// Sentinel persistence errors mapped by Service.
var (
	ErrNotFound      = errors.New("artifacts: not found")
	ErrAlreadyExists = errors.New("artifacts: already exists")
)

// Channel classifies a release distribution track.
type Channel string

// Supported release distribution channels.
const (
	ChannelStable  Channel = "stable"
	ChannelBeta    Channel = "beta"
	ChannelAlpha   Channel = "alpha"
	ChannelNightly Channel = "nightly"
)

// ReleaseStatus tracks whether a release is editable, live, paused (circuit-broken), or yanked.
type ReleaseStatus string

// Supported release lifecycle states.
const (
	StatusDraft     ReleaseStatus = "draft"
	StatusPublished ReleaseStatus = "published"
	StatusPaused    ReleaseStatus = "paused"
	StatusYanked    ReleaseStatus = "yanked"
)

// Platform identifies the target operating system of a release artifact.
type Platform string

// Supported artifact target operating systems.
const (
	PlatformMacOS     Platform = "macos"
	PlatformWindows   Platform = "windows"
	PlatformLinux     Platform = "linux"
	PlatformAndroid   Platform = "android"
	PlatformIOS       Platform = "ios"
	PlatformUniversal Platform = "universal"
)

// Arch identifies the target CPU architecture of a release artifact.
type Arch string

// Supported artifact CPU architectures.
const (
	ArchArm64     Arch = "arm64"
	ArchAmd64     Arch = "amd64"
	ArchUniversal Arch = "universal"
)

// App represents a distributable application belonging to a project.
type App struct {
	ID             string
	WorkspaceID    id.WorkspaceID
	ProjectID      id.ProjectID
	Slug           string
	Name           string
	Summary        string
	PublicEnabled  bool
	DefaultChannel Channel
	MinVersion     string
	ReleaseCount   int64
	TotalDownloads int64
	LatestVersion  string
	CreatedBy      id.UserID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Release represents a versioned release on a channel with rollout and circuit-breaker state.
type Release struct {
	ID                  string
	WorkspaceID         id.WorkspaceID
	AppID               string
	Version             string
	Channel             Channel
	Status              ReleaseStatus
	RolloutPercent      int
	Mandatory           bool
	MinSupportedVersion string
	ReleaseNotes        string
	PauseReason         string
	PublishedAt         *time.Time
	Files               []File
	CreatedBy           id.UserID
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// File represents an uploaded binary artifact bound to a release.
type File struct {
	ID             string
	WorkspaceID    id.WorkspaceID
	AppID          string
	ReleaseID      string
	Filename       string
	Platform       Platform
	Arch           Arch
	ContentType    string
	SizeBytes      int64
	SHA256         string
	StorageRelPath string
	DownloadCount  int64
	CreatedBy      id.UserID
	CreatedAt      time.Time
}

// UpdateCheckInput describes a client checking for updates or an admin running a simulation.
type UpdateCheckInput struct {
	Channel        Channel
	Platform       Platform
	Arch           Arch
	CurrentVersion string
	ClientID       string
}

// UpdateCheckResult reports whether an update is available and why a release was matched or skipped.
type UpdateCheckResult struct {
	UpdateAvailable bool
	Mandatory       bool
	Reason          string
	RolloutBucket   int
	Release         *Release
	MatchedFile     *File
}

// PublicPortalView exposes safe public metadata and published releases for visitors.
type PublicPortalView struct {
	App      App
	Releases []Release
}

// AuditRecord carries redacted audit fields persisted atomically inside domain transactions.
type AuditRecord struct {
	ID          id.AuditID
	WorkspaceID id.WorkspaceID
	ActorID     id.UserID
	Action      string
	TargetType  string
	TargetID    string
	Result      string
	IPAddr      string
	Details     map[string]any
}

// AccessChecker defines the minimal workspace authorization boundary required by artifacts.
type AccessChecker interface {
	CanReadWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
	CanWriteWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
}

// BlobStorage defines safe disk or object persistence for release binary artifacts.
type BlobStorage interface {
	Save(relPath string, r io.Reader, maxBytes int64) (sizeBytes int64, sha256Hex string, err error)
	Open(relPath string) (io.ReadCloser, error)
	Delete(relPath string) error
}

// Store defines transactional persistence for the artifacts domain.
type Store interface {
	Tx
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Tx defines transactional persistence operations owned by the artifacts domain.
type Tx interface {
	CreateApp(ctx context.Context, app App) (App, error)
	GetApp(ctx context.Context, workspaceID id.WorkspaceID, appID string) (App, error)
	GetPublicAppBySlug(ctx context.Context, slug string) (App, error)
	ListApps(ctx context.Context, workspaceID id.WorkspaceID) ([]App, error)
	UpdateApp(ctx context.Context, app App) (App, error)
	DeleteApp(ctx context.Context, workspaceID id.WorkspaceID, appID string) (bool, error)

	CreateRelease(ctx context.Context, rel Release) (Release, error)
	GetRelease(ctx context.Context, workspaceID id.WorkspaceID, appID, releaseID string) (Release, error)
	ListReleases(ctx context.Context, workspaceID id.WorkspaceID, appID string) ([]Release, error)
	ListPublishedReleases(ctx context.Context, workspaceID id.WorkspaceID, appID string) ([]Release, error)
	UpdateRelease(ctx context.Context, rel Release) (Release, error)
	DeleteRelease(ctx context.Context, workspaceID id.WorkspaceID, appID, releaseID string) (bool, error)

	CreateFile(ctx context.Context, f File) (File, error)
	GetFile(ctx context.Context, workspaceID id.WorkspaceID, appID, fileID string) (File, error)
	ListFilesForApp(ctx context.Context, workspaceID id.WorkspaceID, appID string) ([]File, error)
	DeleteFile(ctx context.Context, workspaceID id.WorkspaceID, appID, releaseID, fileID string) (File, error)
	IncrementFileDownloadCount(ctx context.Context, workspaceID id.WorkspaceID, fileID string) error

	RecordAudit(ctx context.Context, rec AuditRecord) error
}
