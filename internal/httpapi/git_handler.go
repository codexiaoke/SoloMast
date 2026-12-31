package httpapi

import (
	"context"
	"errors"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func (h *apiHandler) gitScope(ctx context.Context, workspace string) (delivery.Scope, error) {
	if h.git == nil {
		return delivery.Scope{}, delivery.Offline(nil)
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return delivery.Scope{}, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	ws, err := id.ParseWorkspace(workspace)
	if err != nil {
		return delivery.Scope{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	return delivery.Scope{User: actor.UserID, Username: actor.Username, Workspace: ws}, nil
}

func gitDTO(r delivery.Repository) generated.GitRepository {
	clonePath := "/" + r.WorkspaceID + "/" + r.Name + ".git"
	topics := r.Topics
	if topics == nil {
		topics = []string{}
	}
	out := generated.GitRepository{
		Id:            r.ID,
		WorkspaceId:   r.WorkspaceID,
		Name:          r.Name,
		DefaultBranch: r.DefaultBranch,
		Visibility:    r.Visibility, AllowPrivateFork: r.AllowPrivateFork,
		State:     r.State,
		CreatedAt: r.CreatedAt,
		UpdatedAt: r.UpdatedAt, ArchivedAt: r.ArchivedAt, DeletedAt: r.DeletedAt,
		Description: r.Description,
		Homepage:    r.Homepage,
		Topics:      topics,
		StarCount:   r.StarCount,
		Starred:     r.Starred,
		ForkCount:   r.ForkCount,
		ClonePath:   clonePath,
		SetupHints:  generated.GitSetupHints{ClonePath: clonePath, FirstPush: "git push -u origin HEAD:refs/heads/" + r.DefaultBranch},
	}
	if r.ForkParentRepositoryID != nil {
		out.ForkParentRepositoryId, out.ForkParentWorkspaceId, out.ForkPrivateUpstream = r.ForkParentRepositoryID, r.ForkParentWorkspaceID, &r.ForkPrivateUpstream
	}
	return out
}

func credentialDTO(c delivery.Credential) generated.GitCredential {
	v := generated.GitCredential{Id: c.ID, Kind: c.Kind, Writable: c.Writable, ExpiresAt: c.ExpiresAt}
	if c.Kind == "ssh" {
		v.SshFingerprint = &c.Fingerprint
	}
	return v
}

// ListGitRepositories returns the repositories visible to the current member.
func (h *apiHandler) ListGitRepositories(
	ctx context.Context,
	req generated.ListGitRepositoriesRequestObject,
) (generated.ListGitRepositoriesResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	limit, offset := 50, 0
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	if req.Params.Offset != nil {
		offset = *req.Params.Offset
	}
	list, err := h.git.List(ctx, a, limit, offset, delivery.ListFilter{
		IncludeArchived: req.Params.IncludeArchived == nil || *req.Params.IncludeArchived,
		IncludeDeleted:  derefBool(req.Params.IncludeDeleted),
	})
	if err != nil {
		return nil, err
	}
	out := make([]generated.GitRepository, len(list))
	for i, r := range list {
		out[i] = gitDTO(r)
	}
	return generated.ListGitRepositories200JSONResponse{Items: out}, nil
}

// CreateGitRepository creates a private repository or resumes its initialization.
func (h *apiHandler) CreateGitRepository(
	ctx context.Context,
	req generated.CreateGitRepositoryRequestObject,
) (generated.CreateGitRepositoryResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	body := req.Body
	if body.GitignoreTemplate != nil && !body.GitignoreTemplate.Valid() || body.LicenseTemplate != nil && !body.LicenseTemplate.Valid() {
		return nil, invalidGitBody()
	}
	r, err := h.git.Create(ctx, a, delivery.CreateOptions{
		Name: body.Name, DefaultBranch: derefString(body.DefaultBranch), Description: derefString(body.Description),
		Templates: delivery.Templates{
			InitReadme:        derefBool(body.InitReadme),
			GitignoreTemplate: derefString((*string)(body.GitignoreTemplate)),
			LicenseTemplate:   derefString((*string)(body.LicenseTemplate)),
		},
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateGitRepository201JSONResponse(gitDTO(r)), nil
}

// GetGitRepository reads metadata even while hosting is stopped.
func (h *apiHandler) GetGitRepository(
	ctx context.Context,
	req generated.GetGitRepositoryRequestObject,
) (generated.GetGitRepositoryResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	r, err := h.git.Get(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	return generated.GetGitRepository200JSONResponse(gitDTO(r)), nil
}

// SetGitVisibility preserves the original visibility contract while accepting other repository edits.
func (h *apiHandler) SetGitVisibility(
	ctx context.Context,
	req generated.SetGitVisibilityRequestObject,
) (generated.SetGitVisibilityResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	r, err := h.git.Edit(ctx, a, req.RepositoryId, delivery.RepositoryPatch{
		Name: req.Body.Name, Description: req.Body.Description, Homepage: req.Body.Homepage, Topics: req.Body.Topics,
		DefaultBranch: req.Body.DefaultBranch, Visibility: (*string)(req.Body.Visibility),
		AllowPrivateFork: req.Body.AllowPrivateFork, ConfirmPublicHistory: derefBool(req.Body.ConfirmPublicHistory),
	})
	if err != nil {
		return nil, err
	}
	return generated.SetGitVisibility200JSONResponse(gitDTO(r)), nil
}

// SetGitRepositoryStar bookmarks or unbookmarks a readable repository for the current user.
func (h *apiHandler) SetGitRepositoryStar(
	ctx context.Context,
	req generated.SetGitRepositoryStarRequestObject,
) (generated.SetGitRepositoryStarResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	status, err := h.git.SetStar(ctx, a, req.RepositoryId, req.Body.Starred)
	if err != nil {
		return nil, err
	}
	return generated.SetGitRepositoryStar200JSONResponse{
		Starred:   status.Starred,
		StarCount: status.StarCount,
	}, nil
}

// ArchiveGitRepository closes the repository to writes.
func (h *apiHandler) ArchiveGitRepository(ctx context.Context, req generated.ArchiveGitRepositoryRequestObject) (generated.ArchiveGitRepositoryResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	r, err := h.git.SetArchived(ctx, a, req.RepositoryId, true)
	if err != nil {
		return nil, err
	}
	return generated.ArchiveGitRepository200JSONResponse(gitDTO(r)), nil
}

// UnarchiveGitRepository reopens the repository to authenticated writers.
func (h *apiHandler) UnarchiveGitRepository(ctx context.Context, req generated.UnarchiveGitRepositoryRequestObject) (generated.UnarchiveGitRepositoryResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	r, err := h.git.SetArchived(ctx, a, req.RepositoryId, false)
	if err != nil {
		return nil, err
	}
	return generated.UnarchiveGitRepository200JSONResponse(gitDTO(r)), nil
}

func gitStatsDTO(stats delivery.RepositoryStats) generated.GitRepositoryStats {
	return generated.GitRepositoryStats{
		StorageBytes: stats.StorageBytes, BranchCount: stats.BranchCount, TagCount: stats.TagCount, ObjectCount: stats.ObjectCount,
	}
}

// GetGitRepositoryStats keeps disk I/O off the metadata read path.
func (h *apiHandler) GetGitRepositoryStats(ctx context.Context, req generated.GetGitRepositoryStatsRequestObject) (generated.GetGitRepositoryStatsResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	stats, err := h.git.Stats(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	return generated.GetGitRepositoryStats200JSONResponse(gitStatsDTO(stats)), nil
}

// PreviewGitRepositoryDeletion distinguishes missing statistics from known zero counts.
func (h *apiHandler) PreviewGitRepositoryDeletion(ctx context.Context, req generated.PreviewGitRepositoryDeletionRequestObject) (generated.PreviewGitRepositoryDeletionResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	preview, err := h.git.PreviewDeletion(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	out := generated.PreviewGitRepositoryDeletion200JSONResponse{
		Name: preview.Name, Visibility: preview.Visibility, ActiveCredentialCount: preview.ActiveCredentialCount, StatsAvailable: preview.Stats != nil,
	}
	if preview.Stats != nil {
		out.Stats = new(gitStatsDTO(*preview.Stats))
	}
	return out, nil
}

// DeleteGitRepository requires confirmation of the current clone name.
func (h *apiHandler) DeleteGitRepository(ctx context.Context, req generated.DeleteGitRepositoryRequestObject) (generated.DeleteGitRepositoryResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	if err := h.git.Delete(ctx, a, req.RepositoryId, req.Body.ConfirmName); err != nil {
		return nil, err
	}
	return generated.DeleteGitRepository204Response{}, nil
}

// RestoreGitRepository restores member access without reviving transport credentials.
func (h *apiHandler) RestoreGitRepository(ctx context.Context, req generated.RestoreGitRepositoryRequestObject) (generated.RestoreGitRepositoryResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	r, err := h.git.Restore(ctx, a, req.RepositoryId, req.Params.Name)
	if err != nil {
		return nil, err
	}
	return generated.RestoreGitRepository200JSONResponse(gitDTO(r)), nil
}

// ListGitRefs lists live refs for an authorized repository.
func (h *apiHandler) ListGitRefs(
	ctx context.Context,
	req generated.ListGitRefsRequestObject,
) (generated.ListGitRefsResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	refs, err := h.git.Refs(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	out := make([]generated.GitRef, len(refs))
	for i, v := range refs {
		out[i] = generated.GitRef{Name: v.Name, Oid: v.OID}
	}
	return generated.ListGitRefs200JSONResponse{Items: out}, nil
}

// ListGitCredentials omits all token material.
func (h *apiHandler) ListGitCredentials(
	ctx context.Context,
	req generated.ListGitCredentialsRequestObject,
) (generated.ListGitCredentialsResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	list, err := h.git.Credentials(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	out := make([]generated.GitCredential, len(list))
	for i, v := range list {
		out[i] = credentialDTO(v)
	}
	return generated.ListGitCredentials200JSONResponse{Items: out}, nil
}

// CreateGitCredential enrolls a public key or issues a single-display token.
func (h *apiHandler) CreateGitCredential(
	ctx context.Context,
	req generated.CreateGitCredentialRequestObject,
) (generated.CreateGitCredentialResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	c, token, err := h.git.Issue(ctx, a, req.RepositoryId, string(req.Body.Kind), derefString(req.Body.PublicKey), derefBool(req.Body.Writable), req.Body.ExpiresInHours)
	if err != nil {
		return nil, err
	}
	out := generated.CreateGitCredential201JSONResponse{Credential: credentialDTO(c)}
	if token != "" {
		if response, ok := ctx.Value(ctxKeyCookieWriter{}).(cookieResponder); ok {
			response.w.Header().Set("Cache-Control", "no-store")
		}
		out.Token = &token
	}
	return out, nil
}

// RevokeGitCredential invalidates subsequent authorizations.
func (h *apiHandler) RevokeGitCredential(
	ctx context.Context,
	req generated.RevokeGitCredentialRequestObject,
) (generated.RevokeGitCredentialResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if err = h.git.Revoke(ctx, a, req.RepositoryId, req.CredentialId); err != nil {
		return nil, err
	}
	return generated.RevokeGitCredential204Response{}, nil
}

func invalidGitBody() error {
	return apperr.InvalidArgument("INVALID_GIT_REQUEST", "Invalid request or missing confirmation.")
}

func statusDTO(st gitlocal.Status) generated.GitServiceStatus {
	return generated.GitServiceStatus{State: st.State, HttpEnabled: st.HTTPEnabled, SshEnabled: st.SSHEnabled, LfsEnabled: st.LFSEnabled, ActiveTransfers: st.ActiveTransfers}
}

// GetGitService restricts host-wide activity details to administrators.
func (h *apiHandler) GetGitService(ctx context.Context, _ generated.GetGitServiceRequestObject) (generated.GetGitServiceResponseObject, error) {
	if h.gitHost == nil {
		return nil, delivery.Offline(nil)
	}
	st := h.gitHost.Status(ctx)
	actor, ok := actorFromContext(ctx)
	if !ok || actor.Role != access.RoleSuperAdmin {
		st.ActiveTransfers = 0
	}
	return generated.GetGitService200JSONResponse(statusDTO(st)), nil
}

// ControlGitService limits host-wide interruptions to confirmed administrator actions.
func (h *apiHandler) ControlGitService(
	ctx context.Context,
	req generated.ControlGitServiceRequestObject,
) (generated.ControlGitServiceResponseObject, error) {
	actor, ok := actorFromContext(ctx)
	if !ok || actor.Role != access.RoleSuperAdmin {
		return nil, apperr.Forbidden("HOST_ADMIN_REQUIRED", "Host administrator required.")
	}
	if h.gitHost == nil || h.access == nil {
		return nil, delivery.Offline(errors.New("git controller unavailable"))
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	action := string(req.Body.Action)
	if action != "start" && ((action != "stop" && action != "restart") || !derefBool(req.Body.ConfirmInterruption)) {
		return nil, invalidGitBody()
	}
	entry := access.AuditEntry{
		OperationID: id.NewOperation(),
		ActorID:     actor.UserID,
		Action:      "git.service.request." + action,
		TargetType:  "service",
		TargetID:    "solomast-git",
		Result:      "success",
	}
	if err := h.access.RecordAudit(ctx, entry); err != nil {
		return nil, err
	}
	st, controlErr := h.gitHost.Control(ctx, action)
	entry.Action = "git.service." + action
	if controlErr != nil {
		entry.Result = "failed"
	}
	if err := h.access.RecordAudit(ctx, entry); err != nil {
		return nil, err
	}
	if controlErr != nil {
		return nil, delivery.Offline(controlErr)
	}
	return generated.ControlGitService200JSONResponse(statusDTO(st)), nil
}
