package httpapi

import (
	"context"
	"net/http"

	"solomast/internal/delivery"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func (h *apiHandler) importScope(ctx context.Context, ws string) (delivery.Scope, error) {
	if h.gitImports == nil {
		return delivery.Scope{}, delivery.Offline(nil)
	}
	return h.gitScope(ctx, ws)
}

func (h *apiHandler) importBatch(ctx context.Context, ws string, n int) (delivery.Scope, error) {
	a, err := h.importScope(ctx, ws)
	if err != nil {
		return a, err
	}
	if n < 1 || n > 20 {
		return a, apperr.InvalidArgument("INVALID_IMPORT_BATCH", "Specify 1 to 20 sources.")
	}
	return a, h.access.CanWriteWorkspace(ctx, a.User, a.Workspace)
}

func importProblem(err error) (*string, *string) {
	if app, ok := apperr.As(err); ok && app.Kind != apperr.KindInternal {
		return &app.Code, &app.Message
	}
	return new("GIT_IMPORT_FAILED"), new("Cannot process the repository import.")
}

func importRefs(refs []delivery.RemoteRef) []generated.GitImportRef {
	out := make([]generated.GitImportRef, len(refs))
	for n, r := range refs {
		out[n] = generated.GitImportRef{Name: r.Name, Oid: r.OID, PeeledOid: r.PeeledOID, IsAnnotatedTag: r.IsAnnotatedTag}
	}
	return out
}

// PreviewGitImports preserves request order and isolates source-specific failures.
func (h *apiHandler) PreviewGitImports(ctx context.Context, req generated.PreviewGitImportsRequestObject) (generated.PreviewGitImportsResponseObject, error) {
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	a, err := h.importBatch(ctx, req.WorkspaceId, len(req.Body.Items))
	if err != nil {
		return nil, err
	}
	out := make([]generated.GitImportPreviewResult, len(req.Body.Items))
	for n, in := range req.Body.Items {
		p, e := h.gitImports.PreviewImport(ctx, a, delivery.ImportSource{
			URL: in.SourceUrl, SecretID: derefString(in.SecretId), AuthUsername: derefString(in.AuthUsername),
			SSHKnownHost: derefString(in.SshKnownHost), SSHHostFingerprint: derefString(in.SshHostFingerprint),
		})
		if e != nil {
			out[n].ErrorCode, out[n].ErrorMessage = importProblem(e)
			continue
		}
		out[n].Preview = &generated.GitImportSnapshot{SourceUrl: p.Locator.RedactedURL(), PreviewId: p.PreviewID(),
			DefaultBranch: p.DefaultBranch, ObjectFormat: p.ObjectFormat, Branches: importRefs(p.Branches), Tags: importRefs(p.Tags), SkippedInternalRefCount: p.SkippedInternalRefCount}
	}
	return generated.PreviewGitImports200JSONResponse{Items: out}, nil
}

// StartGitImports commits each accepted reservation independently of its batch peers.
func (h *apiHandler) StartGitImports(ctx context.Context, req generated.StartGitImportsRequestObject) (generated.StartGitImportsResponseObject, error) {
	if req.Body == nil {
		return nil, invalidGitBody()
	}
	a, err := h.importBatch(ctx, req.WorkspaceId, len(req.Body.Items))
	if err != nil {
		return nil, err
	}
	out := make([]generated.GitImportResult, len(req.Body.Items))
	for n, in := range req.Body.Items {
		input := delivery.ImportInput{
			ImportSource: delivery.ImportSource{
				URL: in.SourceUrl, SecretID: derefString(in.SecretId), AuthUsername: derefString(in.AuthUsername),
				SSHKnownHost: derefString(in.SshKnownHost), SSHHostFingerprint: derefString(in.SshHostFingerprint),
			},
			TargetName: in.TargetName, DefaultBranch: derefString(in.DefaultBranch), Description: derefString(in.Description), PreviewID: derefString(in.PreviewId),
		}
		if in.SelectedBranches != nil {
			input.Branches = *in.SelectedBranches
		}
		if in.SelectedTags != nil {
			input.Tags = *in.SelectedTags
		}
		i, e := h.gitImports.StartImport(ctx, a, input)
		if e != nil {
			out[n].ErrorCode, out[n].ErrorMessage = importProblem(e)
			continue
		}
		out[n] = generated.GitImportResult{ImportId: &i.ID, TaskId: &i.TaskID, OperationId: &i.OperationID, RepositoryId: &i.RepositoryID, Status: &i.Status,
			StatusUrl: new(importStatusURL(i))}
	}
	return generated.StartGitImports202JSONResponse{Items: out}, nil
}

func importStatusURL(i delivery.RepositoryImport) string {
	return "/api/v1/workspaces/" + i.WorkspaceID + "/repository-imports/" + i.ID
}

func importDTO(i delivery.RepositoryImport) generated.GitImport {
	out := generated.GitImport{ImportId: i.ID, WorkspaceId: i.WorkspaceID, OperationId: i.OperationID, TaskId: i.TaskID, RepositoryId: i.RepositoryID,
		StatusUrl: importStatusURL(i), SourceUrl: i.Source.URL, TargetName: i.TargetName, DefaultBranch: i.DefaultBranch, Description: i.Description,
		SelectedBranches: i.Selection.Branches, SelectedTags: i.Selection.Tags, Status: generated.GitImportStatus(i.Status), CurrentStep: i.CurrentStep(),
		ErrorCode: i.ErrorCode, ErrorMessage: i.ErrorMessage, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt, FinishedAt: i.FinishedAt}
	if v := i.Verification; v != nil {
		report := &generated.GitImportVerification{OperationId: v.OperationID, ObjectFormat: v.ObjectFormat, FsckPassed: v.FsckPassed, ReadyToPublish: v.ReadyToPublish,
			ImportedBranches: importRefs(v.ImportedBranches), ImportedTags: importRefs(v.ImportedTags),
			MissingLfs: make([]generated.GitMissingLfs, len(v.MissingLFS)), Submodules: make([]generated.GitImportSubmodule, len(v.Submodules)),
			DriftedRefs: make([]generated.GitDriftedRef, len(v.DriftedRefs))}
		for n, m := range v.MissingLFS {
			report.MissingLfs[n] = generated.GitMissingLfs{CommitOid: m.CommitOID, Path: m.Path, Oid: m.OID, Size: m.Size}
		}
		for n, m := range v.Submodules {
			report.Submodules[n] = generated.GitImportSubmodule{CommitOid: m.CommitOID, Path: m.Path, Url: m.URL}
		}
		for n, d := range v.DriftedRefs {
			report.DriftedRefs[n] = generated.GitDriftedRef{Name: d.Name, ExpectedOid: d.ExpectedOID, CurrentOid: d.CurrentOID}
		}
		out.Verification = report
	}
	return out
}

// ListGitImports pages only the authenticated owner's attempts.
func (h *apiHandler) ListGitImports(ctx context.Context, req generated.ListGitImportsRequestObject) (generated.ListGitImportsResponseObject, error) {
	a, err := h.importScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	limit, offset := 20, derefInt(req.Params.Offset)
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	list, err := h.gitImports.ListImports(ctx, a, limit, offset)
	if err != nil {
		return nil, err
	}
	out := make([]generated.GitImport, len(list))
	for n, i := range list {
		out[n] = importDTO(i)
	}
	return generated.ListGitImports200JSONResponse{Items: out, Limit: limit, Offset: offset}, nil
}

// GetGitImport exposes verification evidence without connection credentials.
func (h *apiHandler) GetGitImport(ctx context.Context, req generated.GetGitImportRequestObject) (generated.GetGitImportResponseObject, error) {
	a, err := h.importScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	i, err := h.gitImports.GetImport(ctx, a, req.ImportId)
	if err != nil {
		return nil, err
	}
	return generated.GetGitImport200JSONResponse(importDTO(i)), nil
}

// CancelGitImport cannot undo an accepted publication.
func (h *apiHandler) CancelGitImport(ctx context.Context, req generated.CancelGitImportRequestObject) (generated.CancelGitImportResponseObject, error) {
	a, err := h.importScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	i, err := h.gitImports.CancelImport(ctx, a, req.ImportId)
	if err != nil {
		return nil, err
	}
	return generated.CancelGitImport200JSONResponse(importDTO(i)), nil
}

// RetryGitImport returns the fresh attempt under the original import identifier.
func (h *apiHandler) RetryGitImport(ctx context.Context, req generated.RetryGitImportRequestObject) (generated.RetryGitImportResponseObject, error) {
	a, err := h.importScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	i, err := h.gitImports.RetryImport(ctx, a, req.ImportId)
	if err != nil {
		return nil, err
	}
	return generated.RetryGitImport202JSONResponse(importDTO(i)), nil
}

// The generic cancel endpoint otherwise bypasses both import ownership and the
// publication fence, and a canceled queued job would never run to clean up.
func (h *apiHandler) importTaskCancellation(next generated.StrictHandlerFunc, op string) generated.StrictHandlerFunc {
	if op != "CancelBackgroundTask" || h.gitImports == nil || h.system == nil {
		return next
	}
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		req, ok := request.(generated.CancelBackgroundTaskRequestObject)
		if !ok {
			return nil, invalidGitBody()
		}
		a, err := h.importScope(ctx, req.WorkspaceId)
		if err != nil {
			return nil, err
		}
		key, err := id.ParseTask(req.TaskId)
		if err != nil {
			return next(ctx, w, r, request)
		}
		task, err := h.system.GetTask(ctx, a.User, a.Workspace, key)
		if err != nil {
			return nil, err
		}
		if task.ResourceType != "repository_import" {
			return next(ctx, w, r, request)
		}
		if task.ActorID != a.User {
			return nil, apperr.NotFound("TASK_NOT_FOUND", "Task not found.")
		}
		if task.Status.IsTerminal() {
			return nil, delivery.ImportChanged()
		}
		if _, err = h.gitImports.CancelImportTask(ctx, a, task.ResourceID, key); err != nil {
			return nil, err
		}
		task, err = h.system.GetTask(ctx, a.User, a.Workspace, key)
		if err != nil {
			return nil, err
		}
		return generated.CancelBackgroundTask200JSONResponse(toBackgroundTaskDTO(task)), nil
	}
}
