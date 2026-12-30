package httpapi

import (
	"context"

	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/projects"
)

func readProjectScope(ctx context.Context, workspace, project string) (projects.ProjectScope, error) {
	var scope projects.ProjectScope
	actor, ok := actorFromContext(ctx)
	if !ok {
		return scope, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	ws, err := id.ParseWorkspace(workspace)
	if err != nil {
		return scope, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	p, err := id.ParseProject(project)
	if err != nil {
		return scope, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project.")
	}
	return projects.ProjectScope{WorkspaceID: ws, ProjectID: p, ActorID: actor.UserID}, nil
}

func documentHeaderDTO(h projects.DocumentHeader) generated.DocumentHeader {
	return generated.DocumentHeader{Id: h.ID.String(), Version: h.Version, Path: h.Path, Repository: h.Repository, Commit: h.Commit,
		Title: h.Title, Category: h.Category, Status: generated.DocumentHeaderStatus(h.Status), Decision: h.Decision,
		Summary: h.Summary, CreatedAt: h.CreatedAt, AgentId: h.AgentID.String(), AgentName: h.AgentName, WorkItemIds: h.WorkItemIDs}
}

func documentHeadersDTO(rows []projects.DocumentHeader) []generated.DocumentHeader {
	out := make([]generated.DocumentHeader, 0, len(rows))
	for _, h := range rows {
		out = append(out, documentHeaderDTO(h))
	}
	return out
}

// ListProjectDocuments returns searchable latest snapshots without their bodies.
func (h *apiHandler) ListProjectDocuments(ctx context.Context, req generated.ListProjectDocumentsRequestObject) (generated.ListProjectDocumentsResponseObject, error) {
	svc, err := h.requireProjectsService()
	if err != nil {
		return nil, err
	}
	scope, err := readProjectScope(ctx, req.WorkspaceId, req.ProjectId)
	if err != nil {
		return nil, err
	}
	term := ""
	if req.Params.Q != nil {
		term = *req.Params.Q
	}
	rows, err := svc.ListDocuments(ctx, scope, term)
	if err != nil {
		return nil, err
	}
	return generated.ListProjectDocuments200JSONResponse{Items: documentHeadersDTO(rows)}, nil
}

// GetProjectDocument serves the chosen immutable version and attributed reviews.
func (h *apiHandler) GetProjectDocument(ctx context.Context, req generated.GetProjectDocumentRequestObject) (generated.GetProjectDocumentResponseObject, error) {
	svc, err := h.requireProjectsService()
	if err != nil {
		return nil, err
	}
	scope, err := readProjectScope(ctx, req.WorkspaceId, req.ProjectId)
	if err != nil {
		return nil, err
	}
	doc, err := id.ParseDocument(req.DocumentId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_DOCUMENT_ID", "Invalid document.")
	}
	var version int32
	if req.Params.Version != nil {
		version = *req.Params.Version
		if version < 1 {
			return nil, apperr.InvalidArgument("INVALID_VERSION", "Version must be positive.")
		}
	}
	d, err := svc.GetDocument(ctx, scope, doc, version)
	if err != nil {
		return nil, err
	}
	out := generated.GetProjectDocument200JSONResponse{Info: documentHeaderDTO(d.Info), Markdown: d.Markdown,
		History: documentHeadersDTO(d.History), Sections: []generated.DocumentSection{}, Reviews: []generated.DocumentReview{}}
	for _, section := range d.Sections {
		out.Sections = append(out.Sections, generated.DocumentSection{Line: section.Line, Status: generated.DocumentSectionStatus(section.Status), Decision: section.Decision, WorkItemIds: section.WorkItemIDs})
	}
	for _, r := range d.Reviews {
		out.Reviews = append(out.Reviews, generated.DocumentReview{Id: r.ID.String(), Body: r.Body, AgentId: r.AgentID.String(), AgentName: r.AgentName,
			Version: r.Version, Line: r.Line, CreatedAt: r.CreatedAt, Status: generated.DocumentReviewStatus(r.Status), Resolution: r.Resolution, ResolvedBy: r.ResolvedBy})
	}
	return out, nil
}
