package backups

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/id"
)

const (
	backupFormatVersion   = "solomast-backup-v1"
	defaultIntervalHours  = 24
	defaultRetentionCount = 14
	maxLabelRunes         = 120
)

// Service coordinates workspace/project backup snapshots, integrity verification,
// non-destructive restore previews, and recurring schedule policies.
type Service struct {
	store    Store
	access   AccessChecker
	storage  ArchiveStorage
	provider SnapshotDataProvider
	clock    clock.Clock
}

// New constructs a backups Service with explicit dependencies.
func New(store Store, access AccessChecker, storage ArchiveStorage, provider SnapshotDataProvider, clk clock.Clock) (*Service, error) {
	if store == nil {
		return nil, errors.New("backups store is required")
	}
	if access == nil {
		return nil, errors.New("backups access checker is required")
	}
	if storage == nil {
		return nil, errors.New("backups archive storage is required")
	}
	if provider == nil {
		return nil, errors.New("backups snapshot data provider is required")
	}
	if clk == nil {
		clk = clock.Real()
	}
	return &Service{
		store:    store,
		access:   access,
		storage:  storage,
		provider: provider,
		clock:    clk,
	}, nil
}

// ListSnapshots lists stored workspace backup snapshots ordered newest first.
func (s *Service) ListSnapshots(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) ([]Snapshot, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	return s.store.ListSnapshots(ctx, workspaceID)
}

// CreateSnapshot exports redacted JSON sections into a verified .tar.gz archive on disk.
func (s *Service) CreateSnapshot(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, in CreateSnapshotInput) (Snapshot, error) {
	if workspaceID.IsZero() {
		return Snapshot{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return Snapshot{}, err
	}
	scope := in.Scope
	if scope == "" {
		scope = ScopeWorkspace
	}
	if scope != ScopeWorkspace && scope != ScopeProject {
		return Snapshot{}, apperr.InvalidArgument("INVALID_SCOPE", "Scope must be workspace or project.")
	}
	if scope == ScopeProject && (in.ProjectID == nil || in.ProjectID.IsZero()) {
		return Snapshot{}, apperr.InvalidArgument("PROJECT_REQUIRED", "Project ID is required for project-scoped backups.")
	}
	if scope == ScopeWorkspace {
		in.ProjectID = nil
	}
	sections, err := normalizeSections(in.IncludedSections)
	if err != nil {
		return Snapshot{}, err
	}

	payload, err := s.provider(ctx, workspaceID, in.ProjectID, sections)
	if err != nil {
		return Snapshot{}, fmt.Errorf("collect snapshot data: %w", err)
	}

	now := s.clock.Now().UTC()
	backupID := id.NewWorkspaceBackup()
	counts := make(map[string]int, len(sections))
	for _, sec := range sections {
		counts[sec] = payload[sec].Count
	}
	var prjStr string
	if in.ProjectID != nil {
		prjStr = in.ProjectID.String()
	}
	manifest := Manifest{
		FormatVersion: backupFormatVersion,
		BackupID:      backupID,
		WorkspaceID:   workspaceID.String(),
		Scope:         scope,
		ProjectID:     prjStr,
		Redacted:      true,
		CreatedAt:     now,
		SectionCounts: counts,
	}

	relPath := workspaceID.String() + "/" + backupID + ".tar.gz"
	sizeBytes, shaHex, err := s.storage.WriteArchive(relPath, manifest, payload)
	if err != nil {
		return Snapshot{}, fmt.Errorf("write backup archive: %w", err)
	}

	label := strings.TrimSpace(in.Label)
	if utf8.RuneCountInString(label) > maxLabelRunes {
		label = string([]rune(label)[:maxLabelRunes])
	}
	if label == "" {
		label = fmt.Sprintf("手动快照 %s", now.Format("2006-01-02 15:04 UTC"))
	}

	manifestBytes, err := marshalManifestJSON(manifest)
	if err != nil {
		_ = s.storage.DeleteArchive(relPath)
		return Snapshot{}, fmt.Errorf("marshal manifest: %w", err)
	}

	snap := Snapshot{
		ID:               backupID,
		WorkspaceID:      workspaceID,
		Scope:            scope,
		ProjectID:        in.ProjectID,
		Label:            label,
		IncludedSections: sections,
		Status:           StatusReady,
		SizeBytes:        sizeBytes,
		SHA256:           shaHex,
		StorageRelPath:   relPath,
		Manifest:         manifest,
		CreatedBy:        actorID,
		CreatedAt:        now,
	}
	saved, err := s.store.InsertSnapshot(ctx, snap, manifestBytes)
	if err != nil {
		_ = s.storage.DeleteArchive(relPath)
		return Snapshot{}, fmt.Errorf("persist backup snapshot: %w", err)
	}
	return saved, nil
}

// VerifySnapshot recomputes the archive SHA-256 digest and updates its verified/corrupted state.
func (s *Service) VerifySnapshot(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, backupID string) (VerifyResult, error) {
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return VerifyResult{}, err
	}
	snap, err := s.store.GetSnapshot(ctx, workspaceID, backupID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return VerifyResult{}, apperr.NotFound("BACKUP_NOT_FOUND", "Backup snapshot not found.")
		}
		return VerifyResult{}, fmt.Errorf("get backup: %w", err)
	}
	valid, computed, _, errMsg := s.storage.VerifyArchive(snap.StorageRelPath, snap.SHA256)
	now := s.clock.Now().UTC()
	nextStatus := StatusVerified
	var verifiedAt *time.Time
	if valid {
		verifiedAt = &now
	} else {
		nextStatus = StatusCorrupted
	}
	updated, err := s.store.UpdateSnapshotVerification(ctx, workspaceID, backupID, nextStatus, verifiedAt)
	if err != nil {
		return VerifyResult{}, fmt.Errorf("update backup verification: %w", err)
	}
	return VerifyResult{
		Snapshot:       updated,
		Valid:          valid,
		ComputedSHA256: computed,
		ErrorMessage:   errMsg,
	}, nil
}

// PreviewRestore inspects a backup archive's manifest and compares section counts against live data
// without mutating any workspace records.
func (s *Service) PreviewRestore(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, backupID string) (RestorePreview, error) {
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return RestorePreview{}, err
	}
	snap, err := s.store.GetSnapshot(ctx, workspaceID, backupID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return RestorePreview{}, apperr.NotFound("BACKUP_NOT_FOUND", "Backup snapshot not found.")
		}
		return RestorePreview{}, fmt.Errorf("get backup: %w", err)
	}
	valid, _, manifest, errMsg := s.storage.VerifyArchive(snap.StorageRelPath, snap.SHA256)
	warnings := []string{
		"本快照已按安全规则自动脱敏：不包含明文密钥、用户密码哈希或活跃会话令牌，恢复后需重新配置敏感凭据。",
	}
	if !valid {
		warnings = append(warnings, "归档完整性校验失败："+errMsg)
		return RestorePreview{
			BackupID:      snap.ID,
			IntegrityOK:   false,
			Scope:         snap.Scope,
			Redacted:      true,
			Sections:      []RestoreSectionPreview{},
			Warnings:      warnings,
			ArchiveSHA256: snap.SHA256,
		}, nil
	}

	livePayload, err := s.provider(ctx, workspaceID, snap.ProjectID, snap.IncludedSections)
	if err != nil {
		return RestorePreview{}, fmt.Errorf("collect live counts: %w", err)
	}
	sectionRows := make([]RestoreSectionPreview, 0, len(snap.IncludedSections))
	for _, sec := range snap.IncludedSections {
		arcCnt := manifest.SectionCounts[sec]
		liveCnt := livePayload[sec].Count
		if liveCnt > arcCnt {
			warnings = append(warnings, fmt.Sprintf("分片 %s 当前线上记录数（%d）多于快照记录数（%d），覆盖前请先创建保底快照。", sec, liveCnt, arcCnt))
		}
		sectionRows = append(sectionRows, RestoreSectionPreview{
			Section:      sec,
			ArchiveCount: arcCnt,
			LiveCount:    liveCnt,
		})
	}
	return RestorePreview{
		BackupID:      snap.ID,
		IntegrityOK:   true,
		Scope:         manifest.Scope,
		Redacted:      manifest.Redacted,
		Sections:      sectionRows,
		Warnings:      warnings,
		ArchiveSHA256: snap.SHA256,
	}, nil
}

// OpenDownload opens a verified backup archive stream for download.
func (s *Service) OpenDownload(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, backupID string) (Snapshot, io.ReadCloser, int64, error) {
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return Snapshot{}, nil, 0, err
	}
	snap, err := s.store.GetSnapshot(ctx, workspaceID, backupID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Snapshot{}, nil, 0, apperr.NotFound("BACKUP_NOT_FOUND", "Backup snapshot not found.")
		}
		return Snapshot{}, nil, 0, fmt.Errorf("get backup: %w", err)
	}
	rc, size, err := s.storage.OpenArchive(snap.StorageRelPath)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Snapshot{}, nil, 0, apperr.NotFound("ARCHIVE_MISSING", "Backup archive file is missing on disk.")
		}
		return Snapshot{}, nil, 0, fmt.Errorf("open archive: %w", err)
	}
	return snap, rc, size, nil
}

// DeleteSnapshot removes a backup snapshot record and its archive file on disk.
func (s *Service) DeleteSnapshot(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, backupID string) error {
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return err
	}
	snap, err := s.store.GetSnapshot(ctx, workspaceID, backupID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("BACKUP_NOT_FOUND", "Backup snapshot not found.")
		}
		return fmt.Errorf("get backup: %w", err)
	}
	if err := s.store.DeleteSnapshot(ctx, workspaceID, backupID); err != nil {
		return fmt.Errorf("delete backup record: %w", err)
	}
	_ = s.storage.DeleteArchive(snap.StorageRelPath)
	return nil
}

// GetSchedule returns the workspace's recurring backup schedule (or defaults if not yet saved).
func (s *Service) GetSchedule(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) (Schedule, error) {
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return Schedule{}, err
	}
	sched, err := s.store.GetSchedule(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Schedule{
				ID:               "",
				WorkspaceID:      workspaceID,
				Enabled:          false,
				IntervalHours:    defaultIntervalHours,
				RetentionCount:   defaultRetentionCount,
				IncludedSections: []string{"projects", "work_items", "documents", "ideas", "feedback"},
				UpdatedAt:        s.clock.Now().UTC(),
			}, nil
		}
		return Schedule{}, fmt.Errorf("get backup schedule: %w", err)
	}
	return sched, nil
}

// UpdateSchedule updates the workspace's recurring backup schedule.
func (s *Service) UpdateSchedule(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, in UpdateScheduleInput) (Schedule, error) {
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return Schedule{}, err
	}
	cur, err := s.GetSchedule(ctx, actorID, workspaceID)
	if err != nil {
		return Schedule{}, err
	}
	if cur.ID == "" {
		cur.ID = id.NewBackupSchedule()
	}
	if in.Enabled != nil {
		cur.Enabled = *in.Enabled
	}
	if in.IntervalHours != nil {
		if *in.IntervalHours < 1 || *in.IntervalHours > 720 {
			return Schedule{}, apperr.InvalidArgument("INVALID_INTERVAL", "Interval must be between 1 and 720 hours.")
		}
		cur.IntervalHours = *in.IntervalHours
	}
	if in.RetentionCount != nil {
		if *in.RetentionCount < 1 || *in.RetentionCount > 365 {
			return Schedule{}, apperr.InvalidArgument("INVALID_RETENTION", "Retention count must be between 1 and 365.")
		}
		cur.RetentionCount = *in.RetentionCount
	}
	if in.IncludedSections != nil {
		secs, serr := normalizeSections(in.IncludedSections)
		if serr != nil {
			return Schedule{}, serr
		}
		cur.IncludedSections = secs
	}
	if cur.Enabled {
		next := s.clock.Now().UTC().Add(time.Duration(cur.IntervalHours) * time.Hour)
		cur.NextRunAt = &next
	} else {
		cur.NextRunAt = nil
	}
	return s.store.UpsertSchedule(ctx, cur)
}

func normalizeSections(in []string) ([]string, error) {
	if len(in) == 0 {
		return []string{"projects", "work_items", "documents", "ideas", "feedback"}, nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		sec := strings.ToLower(strings.TrimSpace(raw))
		if !slices.Contains(AllowedSections, sec) {
			return nil, apperr.InvalidArgument("INVALID_SECTION", "Unsupported backup section: "+raw)
		}
		if _, dup := seen[sec]; !dup {
			seen[sec] = struct{}{}
			out = append(out, sec)
		}
	}
	return out, nil
}
