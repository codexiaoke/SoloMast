package httpapi

import (
	"context"
	"io"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
)

// GetGitDiagnostics limits host-wide usage and capacity to the host administrator.
func (h *apiHandler) GetGitDiagnostics(ctx context.Context, _ generated.GetGitDiagnosticsRequestObject) (generated.GetGitDiagnosticsResponseObject, error) {
	actor, ok := actorFromContext(ctx)
	if !ok || actor.Role != access.RoleSuperAdmin {
		return nil, apperr.Forbidden("HOST_ADMIN_REQUIRED", "Host administrator required.")
	}
	if h.gitHost == nil {
		return nil, delivery.Offline(nil)
	}
	d, err := h.gitHost.Diagnostics(ctx)
	if err != nil {
		return nil, delivery.Offline(err)
	}
	return generated.GetGitDiagnostics200JSONResponse{State: d.State, GitVersion: d.GitVersion,
		HttpEnabled: d.HTTPEnabled, SshEnabled: d.SSHEnabled, LfsEnabled: d.LFSEnabled,
		ActiveTransfers: d.ActiveTransfers, PendingPushes: d.PendingPushes,
		StorageTotalBytes: d.StorageTotalBytes, StorageAvailableBytes: d.StorageAvailableBytes,
		HooksHealthy: d.HooksHealthy, CheckedAt: d.CheckedAt}, nil
}

func backupRefs(refs []delivery.Ref) []generated.GitRef {
	out := make([]generated.GitRef, len(refs))
	for i, r := range refs {
		out[i] = generated.GitRef{Name: r.Name, Oid: r.OID}
	}
	return out
}

func backupFiles(files []delivery.BackupFileChecksum) []generated.GitBackupFile {
	out := make([]generated.GitBackupFile, len(files))
	for i, f := range files {
		out[i] = generated.GitBackupFile{RelativePath: f.RelativePath, Size: f.Size, Sha256: f.SHA256}
		if f.OID != "" {
			out[i].Oid = &f.OID
		}
	}
	return out
}

func verificationDTO(v delivery.BackupVerification) generated.GitBackupVerification {
	return generated.GitBackupVerification{BackupId: v.BackupID, Valid: v.Valid, FsckPassed: v.FsckPassed, ChecksumMatches: v.ChecksumMatches,
		RefCount: v.RefCount, SampledBlobCount: v.SampledBlobCount, Errors: append([]string{}, v.Errors...)}
}

func backupDTO(b delivery.RepositoryBackup) generated.GitBackup {
	out := generated.GitBackup{Id: b.ID, WorkspaceId: b.WorkspaceID, RepositoryId: b.RepositoryID,
		TriggerKind: generated.GitBackupTriggerKind(b.TriggerKind), Status: generated.GitBackupStatus(b.Status), OperationId: b.OperationID,
		CreatedBy: b.CreatedBy, CreatedAt: b.CreatedAt, FinishedAt: b.FinishedAt, VerifiedAt: b.VerifiedAt,
		SizeBytes: b.SizeBytes, ErrorCode: b.ErrorCode, ErrorMessage: b.ErrorMessage}
	if v := b.Verification; v != nil {
		out.Verification = new(verificationDTO(*v))
	}
	if m := b.Manifest; m != nil {
		out.Manifest = &generated.GitBackupManifest{Version: m.Version, BackupId: m.BackupID, WorkspaceId: m.WorkspaceID, RepositoryId: m.RepositoryID, RepositoryName: m.RepositoryName,
			DefaultBranch: m.DefaultBranch, ObjectFormat: m.ObjectFormat, CreatedAt: m.CreatedAt, Refs: backupRefs(m.Refs),
			BundleSha256: m.BundleSHA256, BundleSize: m.BundleSize, EmptyRepository: m.EmptyRepository,
			LfsObjects: backupFiles(m.LFSObjects), Attachments: backupFiles(m.Attachments), Notes: m.Notes}
		if m.MetadataSHA256 != "" {
			out.Manifest.MetadataSha256 = &m.MetadataSHA256
		}
	}
	return out
}

// ListGitBackups pages through retained recovery points.
func (h *apiHandler) ListGitBackups(ctx context.Context, req generated.ListGitBackupsRequestObject) (generated.ListGitBackupsResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	limit, offset := 30, 0
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	if req.Params.Offset != nil {
		offset = *req.Params.Offset
	}
	list, err := h.git.ListBackups(ctx, a, req.RepositoryId, limit, offset)
	if err != nil {
		return nil, err
	}
	items := make([]generated.GitBackup, len(list))
	for i, b := range list {
		items[i] = backupDTO(b)
	}
	return generated.ListGitBackups200JSONResponse{Items: items}, nil
}

// CreateGitBackup returns the verified point, including its first restore drill.
func (h *apiHandler) CreateGitBackup(ctx context.Context, req generated.CreateGitBackupRequestObject) (generated.CreateGitBackupResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b, err := h.git.CreateBackup(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	return generated.CreateGitBackup201JSONResponse(backupDTO(b)), nil
}

// GetGitBackup reads a single repository-scoped inventory.
func (h *apiHandler) GetGitBackup(ctx context.Context, req generated.GetGitBackupRequestObject) (generated.GetGitBackupResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b, err := h.git.GetBackup(ctx, a, req.RepositoryId, req.BackupId)
	if err != nil {
		return nil, err
	}
	return generated.GetGitBackup200JSONResponse(backupDTO(b)), nil
}

// VerifyGitBackup exposes integrity and restore-drill results independently.
func (h *apiHandler) VerifyGitBackup(ctx context.Context, req generated.VerifyGitBackupRequestObject) (generated.VerifyGitBackupResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	v, err := h.git.VerifyBackup(ctx, a, req.RepositoryId, req.BackupId)
	if err != nil {
		return nil, err
	}
	return generated.VerifyGitBackup200JSONResponse(verificationDTO(v)), nil
}

func restoreOptions(body *generated.GitBackupRestoreRequest) delivery.RestoreOptions {
	return delivery.RestoreOptions{Overwrite: derefBool(body.Overwrite), ConfirmOverwrite: derefBool(body.ConfirmOverwrite),
		PreviewToken: derefString(body.PreviewToken), OperationID: derefString(body.OperationId), TargetName: derefString(body.TargetName), ConfirmName: derefString(body.ConfirmName)}
}

// PreviewGitBackupRestore shows exactly which references an overwrite would displace.
func (h *apiHandler) PreviewGitBackupRestore(ctx context.Context, req generated.PreviewGitBackupRestoreRequestObject) (generated.PreviewGitBackupRestoreResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	p, err := h.git.PreviewRestore(ctx, a, req.RepositoryId, req.BackupId, restoreOptions(req.Body))
	if err != nil {
		return nil, err
	}
	out := generated.PreviewGitBackupRestore200JSONResponse{PreviewToken: p.PreviewToken, BackupId: p.BackupID, TargetRepositoryId: p.TargetRepositoryID, Overwrite: p.Overwrite, ObjectFormatMismatch: p.ObjectFormatMismatch,
		AddedRefs: backupRefs(p.AddedRefs), RemovedRefs: backupRefs(p.RemovedRefs), UpdatedRefs: make([]generated.GitBackupRefDiff, len(p.UpdatedRefs))}
	for i, d := range p.UpdatedRefs {
		out.UpdatedRefs[i] = generated.GitBackupRefDiff{Name: d.Name, BackupOid: d.BackupOID, CurrentOid: d.CurrentOID}
	}
	return out, nil
}

// RestoreGitBackup returns only the committed target registration.
func (h *apiHandler) RestoreGitBackup(ctx context.Context, req generated.RestoreGitBackupRequestObject) (generated.RestoreGitBackupResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	r, err := h.git.RestoreBackup(ctx, a, req.RepositoryId, req.BackupId, restoreOptions(req.Body))
	if err != nil {
		return nil, err
	}
	return generated.RestoreGitBackup200JSONResponse(gitDTO(r)), nil
}

func backupScheduleDTO(s delivery.BackupSchedule) generated.GitBackupSchedule {
	out := generated.GitBackupSchedule{Enabled: s.Enabled, IntervalHours: s.IntervalHours, RetainCount: s.RetainCount, LastBackupAt: s.LastBackupAt, NextBackupAt: s.NextBackupAt}
	if s.UpdatedBy != "" {
		out.UpdatedBy, out.UpdatedAt = &s.UpdatedBy, &s.UpdatedAt
	}
	return out
}

// GetGitBackupSchedule omits the private River timer identifier.
func (h *apiHandler) GetGitBackupSchedule(ctx context.Context, req generated.GetGitBackupScheduleRequestObject) (generated.GetGitBackupScheduleResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	s, err := h.git.GetBackupSchedule(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	return generated.GetGitBackupSchedule200JSONResponse(backupScheduleDTO(s)), nil
}

// PutGitBackupSchedule replaces a timer without accepting caller-supplied job IDs.
func (h *apiHandler) PutGitBackupSchedule(ctx context.Context, req generated.PutGitBackupScheduleRequestObject) (generated.PutGitBackupScheduleResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	s, err := h.git.PutBackupSchedule(ctx, a, req.RepositoryId, req.Body.Enabled, req.Body.IntervalHours, req.Body.RetainCount)
	if err != nil {
		return nil, err
	}
	return generated.PutGitBackupSchedule200JSONResponse(backupScheduleDTO(s)), nil
}

// ExportGitRepository aborts partial downloads instead of appending a JSON error.
func (h *apiHandler) ExportGitRepository(ctx context.Context, req generated.ExportGitRepositoryRequestObject) (generated.ExportGitRepositoryResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	return nil, streamGitArchive(ctx, generated.GitArchiveFormat(delivery.ArchiveTarGz), func(w io.Writer) error { return h.git.ExportRepository(ctx, a, req.RepositoryId, w) })
}
