package httpapi

import (
	"context"

	"solomast/internal/delivery"
	"solomast/internal/httpapi/generated"
)

func (h *apiHandler) mirrorScope(ctx context.Context, ws string) (delivery.Scope, error) {
	a, err := h.gitScope(ctx, ws)
	if err == nil && h.gitMirrors == nil {
		return a, delivery.Offline(nil)
	}
	return a, err
}

func missingObjectDTO(p delivery.LFSPointerRef) generated.GitMissingLfs {
	return generated.GitMissingLfs{CommitOid: p.CommitOID, Path: p.Path, Oid: p.OID, Size: p.Size}
}

func mirrorRefDTO(ref delivery.MirrorRefPlan) generated.GitMirrorRef {
	return generated.GitMirrorRef{Name: ref.Name, LastBaselineOid: ref.LastBaselineOID, SourceOid: ref.SourceOID, TargetOid: ref.TargetOID,
		Action: generated.GitMirrorRefAction(ref.Action), BlockedReason: ref.BlockedReason, ApprovedForce: ref.ApprovedForce}
}

func mirrorDTO(m delivery.RepositoryMirror) generated.GitMirror {
	out := generated.GitMirror{Id: m.ID, RepositoryId: m.RepositoryID, Direction: generated.GitMirrorDirection(m.Direction), RemoteUrl: m.Remote.URL,
		AuthUsername: m.Remote.AuthUsername, SshKnownHost: m.Remote.SSHKnownHost, SshHostFingerprint: m.Remote.SSHHostFingerprint,
		RequiresSecret: m.RequiresSecret, AllowedBranches: m.AllowedBranches, AllowedTags: m.AllowedTags, Enabled: m.Enabled,
		SyncIntervalMinutes: m.SyncIntervalMinutes, ConfirmExternalPublish: m.ConfirmExternalPublish, Status: generated.GitMirrorStatus(m.Status),
		ActiveOperationId: m.ActiveOperationID, LastBaseline: m.LastBaseline, LastErrorCode: m.LastErrorCode, LastErrorMessage: m.LastErrorMessage,
		LastSyncedAt: m.LastSyncedAt, NextSyncAt: m.NextSyncAt, CreatedBy: m.CreatedBy, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt}
	if m.Remote.SecretID != "" {
		out.SecretId = &m.Remote.SecretID
	}
	if v := m.LastResult; v != nil {
		out.LastResult = &generated.GitMirrorResult{ReportDigest: v.ReportDigest(), NewBaseline: v.NewBaseline, Partial: v.Partial, Applied: pullItems(v.Applied, mirrorRefDTO),
			Blocked: pullItems(v.Blocked, mirrorRefDTO), MissingLfs: pullItems(v.MissingLFS, missingObjectDTO)}
	}
	return out
}

// ListGitMirrors exposes configuration and divergence reports only to administrators.
func (h *apiHandler) ListGitMirrors(ctx context.Context, req generated.ListGitMirrorsRequestObject) (generated.ListGitMirrorsResponseObject, error) {
	a, err := h.mirrorScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	items, err := h.gitMirrors.ListMirrors(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	return generated.ListGitMirrors200JSONResponse{Items: pullItems(items, mirrorDTO)}, nil
}

// CreateGitMirror accepts only a vault reference for authentication.
func (h *apiHandler) CreateGitMirror(ctx context.Context, req generated.CreateGitMirrorRequestObject) (generated.CreateGitMirrorResponseObject, error) {
	a, err := h.mirrorScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitBody()
	}
	m, err := h.gitMirrors.CreateMirror(ctx, a, req.RepositoryId, delivery.MirrorDirection(b.Direction), b.RemoteUrl, delivery.MirrorPatch{
		SecretID: b.SecretId, AuthUsername: b.AuthUsername, SSHKnownHost: b.SshKnownHost, SSHHostFingerprint: b.SshHostFingerprint,
		AllowedBranches: b.AllowedBranches, AllowedTags: b.AllowedTags, Enabled: b.Enabled, SyncIntervalMinutes: b.SyncIntervalMinutes, ConfirmExternalPublish: b.ConfirmExternalPublish})
	if err != nil {
		return nil, err
	}
	return generated.CreateGitMirror201JSONResponse(mirrorDTO(m)), nil
}

// UpdateGitMirror preserves the distinction between omitted and explicitly empty selectors.
func (h *apiHandler) UpdateGitMirror(ctx context.Context, req generated.UpdateGitMirrorRequestObject) (generated.UpdateGitMirrorResponseObject, error) {
	a, err := h.mirrorScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, invalidGitBody()
	}
	m, err := h.gitMirrors.UpdateMirror(ctx, a, req.RepositoryId, req.MirrorId, delivery.MirrorPatch{
		SecretID: b.SecretId, AuthUsername: b.AuthUsername, SSHKnownHost: b.SshKnownHost, SSHHostFingerprint: b.SshHostFingerprint,
		AllowedBranches: b.AllowedBranches, AllowedTags: b.AllowedTags, Enabled: b.Enabled, SyncIntervalMinutes: b.SyncIntervalMinutes, ConfirmExternalPublish: b.ConfirmExternalPublish})
	if err != nil {
		return nil, err
	}
	return generated.UpdateGitMirror200JSONResponse(mirrorDTO(m)), nil
}

// DeleteGitMirror leaves the local and remote histories untouched.
func (h *apiHandler) DeleteGitMirror(ctx context.Context, req generated.DeleteGitMirrorRequestObject) (generated.DeleteGitMirrorResponseObject, error) {
	a, err := h.mirrorScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if err = h.gitMirrors.DeleteMirror(ctx, a, req.RepositoryId, req.MirrorId); err != nil {
		return nil, err
	}
	return generated.DeleteGitMirror204Response{}, nil
}

// TriggerGitMirrorSync returns the queued operation before any remote transfer.
func (h *apiHandler) TriggerGitMirrorSync(ctx context.Context, req generated.TriggerGitMirrorSyncRequestObject) (generated.TriggerGitMirrorSyncResponseObject, error) {
	a, err := h.mirrorScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	var approvals map[string]string
	var digest string
	if req.Body != nil && req.Body.ApprovedForceRefs != nil {
		approvals = *req.Body.ApprovedForceRefs
		digest = derefString(req.Body.ApprovedReportDigest)
	}
	m, err := h.gitMirrors.TriggerMirrorSync(ctx, a, req.RepositoryId, req.MirrorId, approvals, digest)
	if err != nil {
		return nil, err
	}
	return generated.TriggerGitMirrorSync202JSONResponse(mirrorDTO(m)), nil
}

// DetachGitPullMirror retains the synchronization record by default.
func (h *apiHandler) DetachGitPullMirror(ctx context.Context, req generated.DetachGitPullMirrorRequestObject) (generated.DetachGitPullMirrorResponseObject, error) {
	a, err := h.mirrorScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	remove := req.Body != nil && derefBool(req.Body.DeleteMirror)
	if err = h.gitMirrors.DetachPullMirror(ctx, a, req.RepositoryId, req.MirrorId, remove); err != nil {
		return nil, err
	}
	return generated.DetachGitPullMirror204Response{}, nil
}

// GetGitLfsStatus reports storage usage and missing pointers without transfer tickets.
func (h *apiHandler) GetGitLfsStatus(ctx context.Context, req generated.GetGitLfsStatusRequestObject) (generated.GetGitLfsStatusResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	v, err := h.git.GetLFSStatus(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	return generated.GetGitLfsStatus200JSONResponse{LfsEnabled: v.LFSEnabled, ObjectCount: v.ObjectCount, TotalBytes: v.TotalBytes, MissingObjects: pullItems(v.MissingObjects, missingObjectDTO)}, nil
}

// RunGitLfsGc applies the default grace period only when the administrator omits it.
func (h *apiHandler) RunGitLfsGc(ctx context.Context, req generated.RunGitLfsGcRequestObject) (generated.RunGitLfsGcResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	hours := 24
	if req.Body != nil && req.Body.GraceHours != nil {
		hours = *req.Body.GraceHours
	}
	v, err := h.git.RunLFSGC(ctx, a, req.RepositoryId, hours)
	if err != nil {
		return nil, err
	}
	return generated.RunGitLfsGc200JSONResponse{ScannedObjects: v.ScannedObjects, RetainedObjects: v.RetainedObjects, DeletedObjects: v.DeletedObjects, ReclaimedBytes: v.ReclaimedBytes}, nil
}
