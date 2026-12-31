package artifacts

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/id"
)

const (
	maxArtifactBytes   = 512 << 20 // 512 MiB
	maxAppNameLen      = 120
	maxAppSummaryLen   = 2000
	maxReleaseNotesLen = 20_000
	maxFilenameLen     = 180
)

var (
	slugRe     = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	filenameRe = regexp.MustCompile(`^[a-zA-Z0-9._+-]{1,180}$`)
)

// Service orchestrates distribution apps, versioned releases, binary uploads,
// rollout/circuit-breaking controls, public portals, and auto-update checks.
type Service struct {
	store   Store
	access  AccessChecker
	storage BlobStorage
	clock   clock.Clock
}

// New constructs an artifacts Service with explicit dependencies.
func New(store Store, access AccessChecker, storage BlobStorage, clk clock.Clock) (*Service, error) {
	if store == nil {
		return nil, errors.New("artifacts store is required")
	}
	if access == nil {
		return nil, errors.New("artifacts access checker is required")
	}
	if storage == nil {
		return nil, errors.New("artifacts blob storage is required")
	}
	if clk == nil {
		clk = clock.Real()
	}
	return &Service{
		store:   store,
		access:  access,
		storage: storage,
		clock:   clk,
	}, nil
}

// CreateAppInput carries parameters for registering a project distribution app.
type CreateAppInput struct {
	ActorID        id.UserID
	WorkspaceID    id.WorkspaceID
	ProjectID      id.ProjectID
	Slug           string
	Name           string
	Summary        string
	PublicEnabled  bool
	DefaultChannel Channel
	MinVersion     string
	IPAddr         string
}

// UpdateAppInput carries partial patches for a distribution app.
type UpdateAppInput struct {
	ActorID        id.UserID
	WorkspaceID    id.WorkspaceID
	AppID          string
	Name           *string
	Summary        *string
	PublicEnabled  *bool
	DefaultChannel *Channel
	MinVersion     *string
	IPAddr         string
}

// CreateReleaseInput creates a new release (defaults to draft).
type CreateReleaseInput struct {
	ActorID             id.UserID
	WorkspaceID         id.WorkspaceID
	AppID               string
	Version             string
	Channel             Channel
	RolloutPercent      int
	Mandatory           bool
	MinSupportedVersion string
	ReleaseNotes        string
	IPAddr              string
}

// UpdateReleaseInput updates release lifecycle state, rollout percent, or circuit-breaker reason.
type UpdateReleaseInput struct {
	ActorID             id.UserID
	WorkspaceID         id.WorkspaceID
	AppID               string
	ReleaseID           string
	Status              *ReleaseStatus
	RolloutPercent      *int
	Mandatory           *bool
	MinSupportedVersion *string
	ReleaseNotes        *string
	PauseReason         *string
	IPAddr              string
}

// UploadFileInput carries metadata and binary stream for a release artifact upload.
type UploadFileInput struct {
	ActorID     id.UserID
	WorkspaceID id.WorkspaceID
	AppID       string
	ReleaseID   string
	Filename    string
	Platform    Platform
	Arch        Arch
	ContentType string
	Body        io.Reader
	IPAddr      string
}

// ListApps returns all distribution apps in a workspace.
func (s *Service) ListApps(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) ([]App, error) {
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	items, err := s.store.ListApps(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list distribution apps: %w", err)
	}
	return items, nil
}

// CreateApp registers a distribution app bound to a project in workspaceID.
func (s *Service) CreateApp(ctx context.Context, in CreateAppInput) (App, error) {
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return App{}, err
	}
	if in.ProjectID.IsZero() {
		return App{}, apperr.InvalidArgument("INVALID_PROJECT_ID", "Project ID is required.")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > maxAppNameLen {
		return App{}, apperr.InvalidArgument("INVALID_NAME", "App name must be 1-120 characters.")
	}
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	if slug == "" || len(slug) > 80 || !slugRe.MatchString(slug) {
		return App{}, apperr.InvalidArgument("INVALID_SLUG", "Slug must be 1-80 lowercase alphanumeric characters with hyphens.")
	}
	summary := strings.TrimSpace(in.Summary)
	if len(summary) > maxAppSummaryLen {
		return App{}, apperr.InvalidArgument("INVALID_SUMMARY", "Summary is too long.")
	}
	ch := in.DefaultChannel
	if ch == "" {
		ch = ChannelStable
	}
	if !isValidChannel(ch) {
		return App{}, apperr.InvalidArgument("INVALID_CHANNEL", "Unsupported default release channel.")
	}

	var created App
	err := s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		created, txErr = tx.CreateApp(ctx, App{
			ID:             id.NewDistributionApp(),
			WorkspaceID:    in.WorkspaceID,
			ProjectID:      in.ProjectID,
			Slug:           slug,
			Name:           name,
			Summary:        summary,
			PublicEnabled:  in.PublicEnabled,
			DefaultChannel: ch,
			MinVersion:     strings.TrimSpace(in.MinVersion),
			CreatedBy:      in.ActorID,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrAlreadyExists) {
				return apperr.Conflict("SLUG_TAKEN", "This public distribution slug is already in use.")
			}
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("PROJECT_NOT_FOUND", "Target project not found in this workspace.")
			}
			return fmt.Errorf("create distribution app: %w", txErr)
		}
		return tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			ActorID:     in.ActorID,
			Action:      "artifacts.app.created",
			TargetType:  "distribution_app",
			TargetID:    created.ID,
			Result:      "success",
			IPAddr:      in.IPAddr,
			Details:     map[string]any{"slug": created.Slug, "publicEnabled": created.PublicEnabled},
		})
	})
	if err != nil {
		return App{}, err
	}
	return created, nil
}

// UpdateApp updates a distribution app's metadata, public toggle, or minimum version floor.
func (s *Service) UpdateApp(ctx context.Context, in UpdateAppInput) (App, error) {
	if !id.ValidDistributionApp(in.AppID) {
		return App{}, apperr.InvalidArgument("INVALID_APP_ID", "Invalid distribution app ID.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return App{}, err
	}
	var updated App
	err := s.store.InTx(ctx, func(tx Tx) error {
		cur, txErr := tx.GetApp(ctx, in.WorkspaceID, in.AppID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("APP_NOT_FOUND", "Distribution app not found.")
			}
			return fmt.Errorf("load app: %w", txErr)
		}
		if in.Name != nil {
			name := strings.TrimSpace(*in.Name)
			if name == "" || len(name) > maxAppNameLen {
				return apperr.InvalidArgument("INVALID_NAME", "App name must be 1-120 characters.")
			}
			cur.Name = name
		}
		if in.Summary != nil {
			summary := strings.TrimSpace(*in.Summary)
			if len(summary) > maxAppSummaryLen {
				return apperr.InvalidArgument("INVALID_SUMMARY", "Summary is too long.")
			}
			cur.Summary = summary
		}
		if in.PublicEnabled != nil {
			cur.PublicEnabled = *in.PublicEnabled
		}
		if in.DefaultChannel != nil {
			if !isValidChannel(*in.DefaultChannel) {
				return apperr.InvalidArgument("INVALID_CHANNEL", "Unsupported channel.")
			}
			cur.DefaultChannel = *in.DefaultChannel
		}
		if in.MinVersion != nil {
			cur.MinVersion = strings.TrimSpace(*in.MinVersion)
		}
		updated, txErr = tx.UpdateApp(ctx, cur)
		if txErr != nil {
			return fmt.Errorf("update app: %w", txErr)
		}
		return tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			ActorID:     in.ActorID,
			Action:      "artifacts.app.updated",
			TargetType:  "distribution_app",
			TargetID:    updated.ID,
			Result:      "success",
			IPAddr:      in.IPAddr,
			Details:     map[string]any{"publicEnabled": updated.PublicEnabled, "minVersion": updated.MinVersion},
		})
	})
	if err != nil {
		return App{}, err
	}
	return updated, nil
}

// DeleteApp deletes a distribution app and best-effort cleans up stored files.
func (s *Service) DeleteApp(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, appID, ipAddr string) error {
	if !id.ValidDistributionApp(appID) {
		return apperr.InvalidArgument("INVALID_APP_ID", "Invalid distribution app ID.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return err
	}
	files, _ := s.store.ListFilesForApp(ctx, workspaceID, appID)
	err := s.store.InTx(ctx, func(tx Tx) error {
		ok, txErr := tx.DeleteApp(ctx, workspaceID, appID)
		if txErr != nil {
			return fmt.Errorf("delete distribution app: %w", txErr)
		}
		if !ok {
			return apperr.NotFound("APP_NOT_FOUND", "Distribution app not found.")
		}
		return tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: workspaceID,
			ActorID:     actorID,
			Action:      "artifacts.app.deleted",
			TargetType:  "distribution_app",
			TargetID:    appID,
			Result:      "success",
			IPAddr:      ipAddr,
		})
	})
	if err != nil {
		return err
	}
	for _, f := range files {
		_ = s.storage.Delete(f.StorageRelPath)
	}
	return nil
}

// ListReleases returns all releases for an app with their attached files populated.
func (s *Service) ListReleases(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, appID string) ([]Release, error) {
	if !id.ValidDistributionApp(appID) {
		return nil, apperr.InvalidArgument("INVALID_APP_ID", "Invalid distribution app ID.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	if _, err := s.store.GetApp(ctx, workspaceID, appID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("APP_NOT_FOUND", "Distribution app not found.")
		}
		return nil, fmt.Errorf("load app: %w", err)
	}
	releases, err := s.store.ListReleases(ctx, workspaceID, appID)
	if err != nil {
		return nil, fmt.Errorf("list releases: %w", err)
	}
	files, err := s.store.ListFilesForApp(ctx, workspaceID, appID)
	if err != nil {
		return nil, fmt.Errorf("list release files: %w", err)
	}
	attachFiles(releases, files)
	return releases, nil
}

// CreateRelease creates a new draft release on a distribution app.
func (s *Service) CreateRelease(ctx context.Context, in CreateReleaseInput) (Release, error) {
	if !id.ValidDistributionApp(in.AppID) {
		return Release{}, apperr.InvalidArgument("INVALID_APP_ID", "Invalid distribution app ID.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Release{}, err
	}
	version := strings.TrimSpace(in.Version)
	if !parseSemver(version).valid {
		return Release{}, apperr.InvalidArgument("INVALID_VERSION", "Version must follow semantic versioning (e.g., 1.2.0 or v1.2.0-beta.1).")
	}
	ch := in.Channel
	if ch == "" {
		ch = ChannelStable
	}
	if !isValidChannel(ch) {
		return Release{}, apperr.InvalidArgument("INVALID_CHANNEL", "Unsupported channel.")
	}
	rollout := in.RolloutPercent
	if rollout < 0 || rollout > 100 {
		return Release{}, apperr.InvalidArgument("INVALID_ROLLOUT", "Rollout percentage must be between 0 and 100.")
	}
	notes := strings.TrimSpace(in.ReleaseNotes)
	if len(notes) > maxReleaseNotesLen {
		return Release{}, apperr.InvalidArgument("INVALID_NOTES", "Release notes are too long.")
	}

	var created Release
	err := s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		created, txErr = tx.CreateRelease(ctx, Release{
			ID:                  id.NewDistributionRelease(),
			WorkspaceID:         in.WorkspaceID,
			AppID:               in.AppID,
			Version:             version,
			Channel:             ch,
			Status:              StatusDraft,
			RolloutPercent:      rollout,
			Mandatory:           in.Mandatory,
			MinSupportedVersion: strings.TrimSpace(in.MinSupportedVersion),
			ReleaseNotes:        notes,
			CreatedBy:           in.ActorID,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrAlreadyExists) {
				return apperr.Conflict("VERSION_EXISTS", "This version already exists on the selected channel.")
			}
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("APP_NOT_FOUND", "Distribution app not found.")
			}
			return fmt.Errorf("create release: %w", txErr)
		}
		created.Files = []File{}
		return tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			ActorID:     in.ActorID,
			Action:      "artifacts.release.created",
			TargetType:  "distribution_release",
			TargetID:    created.ID,
			Result:      "success",
			IPAddr:      in.IPAddr,
			Details:     map[string]any{"version": created.Version, "channel": string(created.Channel)},
		})
	})
	if err != nil {
		return Release{}, err
	}
	return created, nil
}

// UpdateRelease transitions a release (publish, pause/circuit-break, resume, yank) or adjusts rollout.
func (s *Service) UpdateRelease(ctx context.Context, in UpdateReleaseInput) (Release, error) {
	if !id.ValidDistributionApp(in.AppID) || !id.ValidDistributionRelease(in.ReleaseID) {
		return Release{}, apperr.InvalidArgument("INVALID_ID", "Valid app ID and release ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Release{}, err
	}
	now := s.clock.Now().UTC()
	var updated Release
	err := s.store.InTx(ctx, func(tx Tx) error {
		cur, txErr := tx.GetRelease(ctx, in.WorkspaceID, in.AppID, in.ReleaseID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("RELEASE_NOT_FOUND", "Release not found.")
			}
			return fmt.Errorf("load release: %w", txErr)
		}
		if in.Status != nil {
			if !isValidStatus(*in.Status) {
				return apperr.InvalidArgument("INVALID_STATUS", "Unsupported release status.")
			}
			if cur.Status == StatusYanked && *in.Status != StatusYanked {
				return apperr.Conflict("RELEASE_YANKED", "Yanked releases cannot be republished; publish a new fix version instead.")
			}
			cur.Status = *in.Status
			if cur.Status == StatusPublished && cur.PublishedAt == nil {
				cur.PublishedAt = &now
			}
			if cur.Status == StatusPublished {
				cur.PauseReason = ""
			}
		}
		if in.RolloutPercent != nil {
			if *in.RolloutPercent < 0 || *in.RolloutPercent > 100 {
				return apperr.InvalidArgument("INVALID_ROLLOUT", "Rollout percentage must be between 0 and 100.")
			}
			cur.RolloutPercent = *in.RolloutPercent
		}
		if in.Mandatory != nil {
			cur.Mandatory = *in.Mandatory
		}
		if in.MinSupportedVersion != nil {
			cur.MinSupportedVersion = strings.TrimSpace(*in.MinSupportedVersion)
		}
		if in.ReleaseNotes != nil {
			notes := strings.TrimSpace(*in.ReleaseNotes)
			if len(notes) > maxReleaseNotesLen {
				return apperr.InvalidArgument("INVALID_NOTES", "Release notes are too long.")
			}
			cur.ReleaseNotes = notes
		}
		if in.PauseReason != nil {
			cur.PauseReason = strings.TrimSpace(*in.PauseReason)
		}
		updated, txErr = tx.UpdateRelease(ctx, cur)
		if txErr != nil {
			return fmt.Errorf("update release: %w", txErr)
		}
		return tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			ActorID:     in.ActorID,
			Action:      "artifacts.release.updated",
			TargetType:  "distribution_release",
			TargetID:    updated.ID,
			Result:      "success",
			IPAddr:      in.IPAddr,
			Details: map[string]any{
				"version":        updated.Version,
				"status":         string(updated.Status),
				"rolloutPercent": updated.RolloutPercent,
			},
		})
	})
	if err != nil {
		return Release{}, err
	}
	files, _ := s.store.ListFilesForApp(ctx, in.WorkspaceID, in.AppID)
	rels := []Release{updated}
	attachFiles(rels, files)
	return rels[0], nil
}

// DeleteRelease deletes a draft release and cleans up any uploaded binaries.
func (s *Service) DeleteRelease(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, appID, releaseID, ipAddr string) error {
	if !id.ValidDistributionApp(appID) || !id.ValidDistributionRelease(releaseID) {
		return apperr.InvalidArgument("INVALID_ID", "Valid app ID and release ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return err
	}
	allFiles, _ := s.store.ListFilesForApp(ctx, workspaceID, appID)
	err := s.store.InTx(ctx, func(tx Tx) error {
		cur, txErr := tx.GetRelease(ctx, workspaceID, appID, releaseID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("RELEASE_NOT_FOUND", "Release not found.")
			}
			return fmt.Errorf("load release: %w", txErr)
		}
		if cur.Status == StatusPublished {
			return apperr.Conflict("CANNOT_DELETE_PUBLISHED", "Yank or pause a published release instead of deleting it.")
		}
		if _, txErr = tx.DeleteRelease(ctx, workspaceID, appID, releaseID); txErr != nil {
			return fmt.Errorf("delete release: %w", txErr)
		}
		return tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: workspaceID,
			ActorID:     actorID,
			Action:      "artifacts.release.deleted",
			TargetType:  "distribution_release",
			TargetID:    releaseID,
			Result:      "success",
			IPAddr:      ipAddr,
		})
	})
	if err != nil {
		return err
	}
	for _, f := range allFiles {
		if f.ReleaseID == releaseID {
			_ = s.storage.Delete(f.StorageRelPath)
		}
	}
	return nil
}

// UploadFile streams a release binary to disk, computes its SHA-256, and registers it in DB.
func (s *Service) UploadFile(ctx context.Context, in UploadFileInput) (File, error) {
	if !id.ValidDistributionApp(in.AppID) || !id.ValidDistributionRelease(in.ReleaseID) {
		return File{}, apperr.InvalidArgument("INVALID_ID", "Valid app ID and release ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return File{}, err
	}
	filename := filepath.Base(strings.TrimSpace(in.Filename))
	if !filenameRe.MatchString(filename) || filename == "." || filename == ".." {
		return File{}, apperr.InvalidArgument("INVALID_FILENAME", "Filename must be 1-180 safe characters without path separators.")
	}
	if !isValidPlatform(in.Platform) {
		return File{}, apperr.InvalidArgument("INVALID_PLATFORM", "Unsupported artifact platform.")
	}
	if !isValidArch(in.Arch) {
		return File{}, apperr.InvalidArgument("INVALID_ARCH", "Unsupported artifact architecture.")
	}
	rel, err := s.store.GetRelease(ctx, in.WorkspaceID, in.AppID, in.ReleaseID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return File{}, apperr.NotFound("RELEASE_NOT_FOUND", "Release not found.")
		}
		return File{}, fmt.Errorf("load release: %w", err)
	}
	if rel.Status == StatusYanked {
		return File{}, apperr.Conflict("RELEASE_YANKED", "Cannot upload files to a yanked release.")
	}

	fileID := id.NewDistributionFile()
	relPath := filepath.Join(in.WorkspaceID.String(), in.AppID, in.ReleaseID, fileID+"-"+filename)
	sizeBytes, shaHex, err := s.storage.Save(relPath, in.Body, maxArtifactBytes)
	if err != nil {
		if errors.Is(err, ErrPayloadTooLarge) {
			return File{}, apperr.InvalidArgument("FILE_TOO_LARGE", "Artifact file exceeds 512 MiB limit.")
		}
		return File{}, fmt.Errorf("save artifact blob: %w", err)
	}

	ct := strings.TrimSpace(in.ContentType)
	if ct == "" {
		ct = "application/octet-stream"
	}
	var created File
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		created, txErr = tx.CreateFile(ctx, File{
			ID:             fileID,
			WorkspaceID:    in.WorkspaceID,
			AppID:          in.AppID,
			ReleaseID:      in.ReleaseID,
			Filename:       filename,
			Platform:       in.Platform,
			Arch:           in.Arch,
			ContentType:    ct,
			SizeBytes:      sizeBytes,
			SHA256:         shaHex,
			StorageRelPath: relPath,
			CreatedBy:      in.ActorID,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrAlreadyExists) {
				return apperr.Conflict("FILENAME_EXISTS", "A file with this filename already exists in this release.")
			}
			return fmt.Errorf("record artifact file: %w", txErr)
		}
		return tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			ActorID:     in.ActorID,
			Action:      "artifacts.file.uploaded",
			TargetType:  "distribution_file",
			TargetID:    created.ID,
			Result:      "success",
			IPAddr:      in.IPAddr,
			Details: map[string]any{
				"filename":  created.Filename,
				"platform":  string(created.Platform),
				"arch":      string(created.Arch),
				"sizeBytes": created.SizeBytes,
			},
		})
	})
	if err != nil {
		_ = s.storage.Delete(relPath)
		return File{}, err
	}
	return created, nil
}

// DeleteFile removes an uploaded binary from a release.
func (s *Service) DeleteFile(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, appID, releaseID, fileID, ipAddr string) error {
	if !id.ValidDistributionApp(appID) || !id.ValidDistributionRelease(releaseID) || !id.ValidDistributionFile(fileID) {
		return apperr.InvalidArgument("INVALID_ID", "Valid app, release, and file IDs are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return err
	}
	var removed File
	err := s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		removed, txErr = tx.DeleteFile(ctx, workspaceID, appID, releaseID, fileID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("FILE_NOT_FOUND", "Release artifact file not found.")
			}
			return fmt.Errorf("delete artifact file: %w", txErr)
		}
		return tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: workspaceID,
			ActorID:     actorID,
			Action:      "artifacts.file.deleted",
			TargetType:  "distribution_file",
			TargetID:    fileID,
			Result:      "success",
			IPAddr:      ipAddr,
			Details:     map[string]any{"filename": removed.Filename},
		})
	})
	if err != nil {
		return err
	}
	_ = s.storage.Delete(removed.StorageRelPath)
	return nil
}

// PreviewUpdate simulates an auto-update check for an authenticated operator.
func (s *Service) PreviewUpdate(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, appID string, in UpdateCheckInput) (UpdateCheckResult, error) {
	if !id.ValidDistributionApp(appID) {
		return UpdateCheckResult{}, apperr.InvalidArgument("INVALID_APP_ID", "Invalid distribution app ID.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return UpdateCheckResult{}, err
	}
	app, err := s.store.GetApp(ctx, workspaceID, appID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return UpdateCheckResult{}, apperr.NotFound("APP_NOT_FOUND", "Distribution app not found.")
		}
		return UpdateCheckResult{}, fmt.Errorf("load app: %w", err)
	}
	releases, err := s.store.ListPublishedReleases(ctx, workspaceID, appID)
	if err != nil {
		return UpdateCheckResult{}, fmt.Errorf("list published releases: %w", err)
	}
	files, err := s.store.ListFilesForApp(ctx, workspaceID, appID)
	if err != nil {
		return UpdateCheckResult{}, fmt.Errorf("list files: %w", err)
	}
	attachFiles(releases, files)
	return EvaluateUpdate(app, releases, in), nil
}

// GetPublicPortal returns safe public metadata and published releases for an enabled app slug.
func (s *Service) GetPublicPortal(ctx context.Context, slug string) (PublicPortalView, error) {
	app, err := s.store.GetPublicAppBySlug(ctx, strings.ToLower(strings.TrimSpace(slug)))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return PublicPortalView{}, apperr.NotFound("PORTAL_NOT_FOUND", "Public distribution portal not found.")
		}
		return PublicPortalView{}, fmt.Errorf("load public distribution app: %w", err)
	}
	releases, err := s.store.ListPublishedReleases(ctx, app.WorkspaceID, app.ID)
	if err != nil {
		return PublicPortalView{}, fmt.Errorf("list public releases: %w", err)
	}
	files, err := s.store.ListFilesForApp(ctx, app.WorkspaceID, app.ID)
	if err != nil {
		return PublicPortalView{}, fmt.Errorf("list public files: %w", err)
	}
	attachFiles(releases, files)
	return PublicPortalView{App: app, Releases: releases}, nil
}

// CheckPublicUpdate evaluates an anonymous client auto-update check against a public app.
func (s *Service) CheckPublicUpdate(ctx context.Context, slug string, in UpdateCheckInput) (UpdateCheckResult, error) {
	portal, err := s.GetPublicPortal(ctx, slug)
	if err != nil {
		return UpdateCheckResult{}, err
	}
	return EvaluateUpdate(portal.App, portal.Releases, in), nil
}

// OpenPublicDownload opens a published release file for streaming public download and bumps counter.
func (s *Service) OpenPublicDownload(ctx context.Context, slug, fileID string) (File, io.ReadCloser, error) {
	if !id.ValidDistributionFile(fileID) {
		return File{}, nil, apperr.NotFound("FILE_NOT_FOUND", "Artifact file not found.")
	}
	app, err := s.store.GetPublicAppBySlug(ctx, strings.ToLower(strings.TrimSpace(slug)))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return File{}, nil, apperr.NotFound("PORTAL_NOT_FOUND", "Public distribution portal not found.")
		}
		return File{}, nil, fmt.Errorf("load public app: %w", err)
	}
	f, err := s.store.GetFile(ctx, app.WorkspaceID, app.ID, fileID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return File{}, nil, apperr.NotFound("FILE_NOT_FOUND", "Artifact file not found.")
		}
		return File{}, nil, fmt.Errorf("load artifact file: %w", err)
	}
	rel, err := s.store.GetRelease(ctx, app.WorkspaceID, app.ID, f.ReleaseID)
	if err != nil || rel.Status != StatusPublished {
		return File{}, nil, apperr.NotFound("FILE_NOT_FOUND", "This release is not publicly downloadable.")
	}
	rc, err := s.storage.Open(f.StorageRelPath)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return File{}, nil, apperr.NotFound("FILE_NOT_FOUND", "Artifact binary is missing from storage.")
		}
		return File{}, nil, fmt.Errorf("open artifact blob: %w", err)
	}
	_ = s.store.IncrementFileDownloadCount(ctx, app.WorkspaceID, f.ID)
	return f, rc, nil
}

func attachFiles(releases []Release, files []File) {
	byRel := make(map[string][]File, len(releases))
	for _, f := range files {
		byRel[f.ReleaseID] = append(byRel[f.ReleaseID], f)
	}
	for i := range releases {
		releases[i].Files = byRel[releases[i].ID]
		if releases[i].Files == nil {
			releases[i].Files = []File{}
		}
	}
}

func isValidChannel(c Channel) bool {
	switch c {
	case ChannelStable, ChannelBeta, ChannelAlpha, ChannelNightly:
		return true
	default:
		return false
	}
}

func isValidStatus(st ReleaseStatus) bool {
	switch st {
	case StatusDraft, StatusPublished, StatusPaused, StatusYanked:
		return true
	default:
		return false
	}
}

func isValidPlatform(p Platform) bool {
	switch p {
	case PlatformMacOS, PlatformWindows, PlatformLinux, PlatformAndroid, PlatformIOS, PlatformUniversal:
		return true
	default:
		return false
	}
}

func isValidArch(a Arch) bool {
	switch a {
	case ArchArm64, ArchAmd64, ArchUniversal:
		return true
	default:
		return false
	}
}
