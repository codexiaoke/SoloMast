package httpapi

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"solomast/internal/backups"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func (h *apiHandler) backupsService() (*backups.Service, error) {
	if h.backups == nil {
		return nil, apperr.Unavailable("BACKUPS_UNAVAILABLE", "Workspace backup service is unavailable.", nil)
	}
	return h.backups, nil
}

func backupSnapshotDTO(s backups.Snapshot) generated.WorkspaceBackupSnapshot {
	counts := s.Manifest.SectionCounts
	if counts == nil {
		counts = map[string]int{}
	}
	secs := s.IncludedSections
	if secs == nil {
		secs = []string{}
	}
	out := generated.WorkspaceBackupSnapshot{
		Id:               s.ID,
		WorkspaceId:      s.WorkspaceID.String(),
		Scope:            generated.WorkspaceBackupScope(s.Scope),
		Label:            s.Label,
		IncludedSections: secs,
		Status:           generated.WorkspaceBackupStatus(s.Status),
		SizeBytes:        s.SizeBytes,
		Sha256:           s.SHA256,
		SectionCounts:    counts,
		Redacted:         true,
		DownloadUrl:      fmt.Sprintf("/api/v1/workspaces/%s/backups/%s/download", s.WorkspaceID.String(), s.ID),
		VerifiedAt:       s.VerifiedAt,
		CreatedBy:        s.CreatedBy.String(),
		CreatedAt:        s.CreatedAt,
	}
	if s.ProjectID != nil && !s.ProjectID.IsZero() {
		pid := s.ProjectID.String()
		out.ProjectId = &pid
	}
	return out
}

func workspaceBackupScheduleDTO(s backups.Schedule) generated.WorkspaceBackupSchedule {
	secs := s.IncludedSections
	if secs == nil {
		secs = []string{}
	}
	out := generated.WorkspaceBackupSchedule{
		WorkspaceId:      s.WorkspaceID.String(),
		Enabled:          s.Enabled,
		IntervalHours:    int(s.IntervalHours),
		RetentionCount:   int(s.RetentionCount),
		IncludedSections: secs,
		LastRunAt:        s.LastRunAt,
		NextRunAt:        s.NextRunAt,
		UpdatedAt:        s.UpdatedAt,
	}
	if s.ID != "" {
		idStr := s.ID
		out.Id = &idStr
	}
	return out
}

// ListWorkspaceBackups lists redacted workspace and project backup snapshots.
func (h *apiHandler) ListWorkspaceBackups(
	ctx context.Context,
	req generated.ListWorkspaceBackupsRequestObject,
) (generated.ListWorkspaceBackupsResponseObject, error) {
	svc, err := h.backupsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication is required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	snaps, err := svc.ListSnapshots(ctx, actor.UserID, wsID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.WorkspaceBackupSnapshot, 0, len(snaps))
	for _, s := range snaps {
		items = append(items, backupSnapshotDTO(s))
	}
	return generated.ListWorkspaceBackups200JSONResponse{Items: items}, nil
}

// CreateWorkspaceBackup builds a redacted .tar.gz snapshot archive with SHA-256 checksum.
func (h *apiHandler) CreateWorkspaceBackup(
	ctx context.Context,
	req generated.CreateWorkspaceBackupRequestObject,
) (generated.CreateWorkspaceBackupResponseObject, error) {
	svc, err := h.backupsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication is required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	var in backups.CreateSnapshotInput
	if req.Body != nil {
		if req.Body.Scope != nil {
			in.Scope = backups.Scope(*req.Body.Scope)
		}
		if req.Body.ProjectId != nil && *req.Body.ProjectId != "" {
			pid, perr := id.ParseProject(*req.Body.ProjectId)
			if perr != nil {
				return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project ID.")
			}
			in.ProjectID = &pid
		}
		if req.Body.Label != nil {
			in.Label = *req.Body.Label
		}
		if req.Body.IncludedSections != nil {
			in.IncludedSections = *req.Body.IncludedSections
		}
	}
	snap, err := svc.CreateSnapshot(ctx, actor.UserID, wsID, in)
	if err != nil {
		return nil, err
	}
	return generated.CreateWorkspaceBackup201JSONResponse(backupSnapshotDTO(snap)), nil
}

// DeleteWorkspaceBackup removes a backup snapshot record and its archive file.
func (h *apiHandler) DeleteWorkspaceBackup(
	ctx context.Context,
	req generated.DeleteWorkspaceBackupRequestObject,
) (generated.DeleteWorkspaceBackupResponseObject, error) {
	svc, err := h.backupsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication is required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	if err := svc.DeleteSnapshot(ctx, actor.UserID, wsID, req.BackupId); err != nil {
		return nil, err
	}
	return generated.DeleteWorkspaceBackup204Response{}, nil
}

// VerifyWorkspaceBackup recomputes SHA-256 and verifies tar.gz archive structure.
func (h *apiHandler) VerifyWorkspaceBackup(
	ctx context.Context,
	req generated.VerifyWorkspaceBackupRequestObject,
) (generated.VerifyWorkspaceBackupResponseObject, error) {
	svc, err := h.backupsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication is required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	res, err := svc.VerifySnapshot(ctx, actor.UserID, wsID, req.BackupId)
	if err != nil {
		return nil, err
	}
	out := generated.VerifyWorkspaceBackup200JSONResponse{
		Snapshot:       backupSnapshotDTO(res.Snapshot),
		Valid:          res.Valid,
		ComputedSha256: res.ComputedSHA256,
	}
	if res.ErrorMessage != "" {
		msg := res.ErrorMessage
		out.ErrorMessage = &msg
	}
	return out, nil
}

// PreviewWorkspaceBackupRestore inspects an archive and returns non-destructive restore impact.
func (h *apiHandler) PreviewWorkspaceBackupRestore(
	ctx context.Context,
	req generated.PreviewWorkspaceBackupRestoreRequestObject,
) (generated.PreviewWorkspaceBackupRestoreResponseObject, error) {
	svc, err := h.backupsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication is required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	prev, err := svc.PreviewRestore(ctx, actor.UserID, wsID, req.BackupId)
	if err != nil {
		return nil, err
	}
	secs := make([]generated.RestoreSectionPreviewItem, 0, len(prev.Sections))
	for _, s := range prev.Sections {
		secs = append(secs, generated.RestoreSectionPreviewItem{
			Section:      s.Section,
			ArchiveCount: s.ArchiveCount,
			LiveCount:    s.LiveCount,
		})
	}
	warnings := prev.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	return generated.PreviewWorkspaceBackupRestore200JSONResponse{
		BackupId:      prev.BackupID,
		IntegrityOk:   prev.IntegrityOK,
		Scope:         generated.WorkspaceBackupScope(prev.Scope),
		Redacted:      prev.Redacted,
		Sections:      secs,
		Warnings:      warnings,
		ArchiveSha256: prev.ArchiveSHA256,
	}, nil
}

// GetWorkspaceBackupSchedule returns the workspace recurring backup policy.
func (h *apiHandler) GetWorkspaceBackupSchedule(
	ctx context.Context,
	req generated.GetWorkspaceBackupScheduleRequestObject,
) (generated.GetWorkspaceBackupScheduleResponseObject, error) {
	svc, err := h.backupsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication is required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	sched, err := svc.GetSchedule(ctx, actor.UserID, wsID)
	if err != nil {
		return nil, err
	}
	return generated.GetWorkspaceBackupSchedule200JSONResponse(workspaceBackupScheduleDTO(sched)), nil
}

// UpdateWorkspaceBackupSchedule updates the workspace recurring backup schedule.
func (h *apiHandler) UpdateWorkspaceBackupSchedule(
	ctx context.Context,
	req generated.UpdateWorkspaceBackupScheduleRequestObject,
) (generated.UpdateWorkspaceBackupScheduleResponseObject, error) {
	svc, err := h.backupsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication is required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	if req.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_BODY", "Request body is required.")
	}
	in := backups.UpdateScheduleInput{Enabled: req.Body.Enabled}
	if req.Body.IntervalHours != nil {
		if *req.Body.IntervalHours < 1 || *req.Body.IntervalHours > 720 {
			return nil, apperr.InvalidArgument("INVALID_INTERVAL", "Interval must be between 1 and 720 hours.")
		}
		v := int32(*req.Body.IntervalHours) //nolint:gosec // G115: bounds verified directly above
		in.IntervalHours = &v
	}
	if req.Body.RetentionCount != nil {
		if *req.Body.RetentionCount < 1 || *req.Body.RetentionCount > 365 {
			return nil, apperr.InvalidArgument("INVALID_RETENTION", "Retention count must be between 1 and 365.")
		}
		v := int32(*req.Body.RetentionCount) //nolint:gosec // G115: bounds verified directly above
		in.RetentionCount = &v
	}
	if req.Body.IncludedSections != nil {
		in.IncludedSections = *req.Body.IncludedSections
	}
	sched, err := svc.UpdateSchedule(ctx, actor.UserID, wsID, in)
	if err != nil {
		return nil, err
	}
	return generated.UpdateWorkspaceBackupSchedule200JSONResponse(workspaceBackupScheduleDTO(sched)), nil
}

// handleDownloadWorkspaceBackup streams a verified backup .tar.gz archive to an authenticated workspace member.
func handleDownloadWorkspaceBackup(svc *backups.Service, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := actorFromContext(r.Context())
		if !ok {
			writeError(w, r, logger, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication is required."))
			return
		}
		wsID, err := id.ParseWorkspace(chi.URLParam(r, "workspaceId"))
		if err != nil {
			writeError(w, r, logger, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID."))
			return
		}
		backupID := chi.URLParam(r, "backupId")
		snap, rc, size, err := svc.OpenDownload(r.Context(), actor.UserID, wsID, backupID)
		if err != nil {
			writeError(w, r, logger, err)
			return
		}
		defer func() { _ = rc.Close() }()

		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="solomast-backup-%s.tar.gz"`, snap.ID))
		w.Header().Set("X-SoloMast-SHA256", snap.SHA256)
		if size > 0 {
			w.Header().Set("Content-Length", fmt.Sprintf("%d", size))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, rc)
	}
}
