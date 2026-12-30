package httpapi

import (
	"context"

	"solomast/internal/delivery"
	"solomast/internal/httpapi/generated"
)

// CreateGitFork takes the source workspace from the route and the destination from the request.
func (h *apiHandler) CreateGitFork(ctx context.Context, req generated.CreateGitForkRequestObject) (generated.CreateGitForkResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	r, err := h.git.ForkRepository(ctx, a, req.RepositoryId, delivery.ForkOptions{Name: req.Body.Name,
		Description: derefString(req.Body.Description), TargetWorkspaceID: derefString(req.Body.TargetWorkspaceId)})
	if err != nil {
		return nil, err
	}
	return generated.CreateGitFork201JSONResponse(gitDTO(r)), nil
}

// ListGitForks exposes only the caller's visible direct forks.
func (h *apiHandler) ListGitForks(ctx context.Context, req generated.ListGitForksRequestObject) (generated.ListGitForksResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	var limit, offset int32 = 30, 0
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	if req.Params.Offset != nil {
		offset = *req.Params.Offset
	}
	list, err := h.git.ListForks(ctx, a, req.RepositoryId, limit, offset)
	if err != nil {
		return nil, err
	}
	return generated.ListGitForks200JSONResponse{Items: pullItems(list, gitDTO)}, nil
}

func forkSyncDTO(v delivery.ForkSyncResult) generated.GitForkSyncResult {
	out := generated.GitForkSyncResult{Status: generated.GitForkSyncResultStatus(v.Status), Branch: v.Branch,
		UpstreamOid: v.UpstreamOID, ForkOid: v.ForkOID, MergeBaseOid: v.MergeBaseOID}
	if v.ResultOID != "" {
		out.ResultOid = &v.ResultOID
	}
	return out
}

// PreviewGitForkSync reports both tips and their common history without moving either ref.
func (h *apiHandler) PreviewGitForkSync(ctx context.Context, req generated.PreviewGitForkSyncRequestObject) (generated.PreviewGitForkSyncResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	out, err := h.git.PreviewSyncFork(ctx, a, req.RepositoryId, req.Body.Branch)
	if err != nil {
		return nil, err
	}
	return generated.PreviewGitForkSync200JSONResponse(forkSyncDTO(out)), nil
}

// SyncGitFork requires the fork tip seen by the caller.
func (h *apiHandler) SyncGitFork(ctx context.Context, req generated.SyncGitForkRequestObject) (generated.SyncGitForkResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	out, err := h.git.SyncForkBranch(ctx, a, req.RepositoryId, req.Body.Branch, req.Body.ExpectedForkOid)
	if err != nil {
		return nil, err
	}
	return generated.SyncGitFork200JSONResponse(forkSyncDTO(out)), nil
}
