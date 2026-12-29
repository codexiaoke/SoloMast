package httpapi

import (
	"context"

	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
)

func notImplementedError() error {
	return apperr.NotImplemented("NOT_IMPLEMENTED", "This endpoint is not implemented yet.")
}

// ListIdeas returns 501 until the projects domain (B3) is wired.
func (h *apiHandler) ListIdeas(
	_ context.Context,
	_ generated.ListIdeasRequestObject,
) (generated.ListIdeasResponseObject, error) {
	return nil, notImplementedError()
}

// CreateIdea returns 501 until the projects domain (B3) is wired.
func (h *apiHandler) CreateIdea(
	_ context.Context,
	_ generated.CreateIdeaRequestObject,
) (generated.CreateIdeaResponseObject, error) {
	return nil, notImplementedError()
}

// GetIdea returns 501 until the projects domain (B3) is wired.
func (h *apiHandler) GetIdea(
	_ context.Context,
	_ generated.GetIdeaRequestObject,
) (generated.GetIdeaResponseObject, error) {
	return nil, notImplementedError()
}

// UpdateIdea returns 501 until the projects domain (B3) is wired.
func (h *apiHandler) UpdateIdea(
	_ context.Context,
	_ generated.UpdateIdeaRequestObject,
) (generated.UpdateIdeaResponseObject, error) {
	return nil, notImplementedError()
}

// ConvertIdeaToProject returns 501 until the projects domain (B3) is wired.
func (h *apiHandler) ConvertIdeaToProject(
	_ context.Context,
	_ generated.ConvertIdeaToProjectRequestObject,
) (generated.ConvertIdeaToProjectResponseObject, error) {
	return nil, notImplementedError()
}

// ListProjects returns 501 until the projects domain (B3) is wired.
func (h *apiHandler) ListProjects(
	_ context.Context,
	_ generated.ListProjectsRequestObject,
) (generated.ListProjectsResponseObject, error) {
	return nil, notImplementedError()
}

// CreateProject returns 501 until the projects domain (B3) is wired.
func (h *apiHandler) CreateProject(
	_ context.Context,
	_ generated.CreateProjectRequestObject,
) (generated.CreateProjectResponseObject, error) {
	return nil, notImplementedError()
}

// GetProject returns 501 until the projects domain (B3) is wired.
func (h *apiHandler) GetProject(
	_ context.Context,
	_ generated.GetProjectRequestObject,
) (generated.GetProjectResponseObject, error) {
	return nil, notImplementedError()
}

// UpdateProject returns 501 until the projects domain (B3) is wired.
func (h *apiHandler) UpdateProject(
	_ context.Context,
	_ generated.UpdateProjectRequestObject,
) (generated.UpdateProjectResponseObject, error) {
	return nil, notImplementedError()
}

// ListTimelineEvents returns 501 until the system domain (B3) is wired.
func (h *apiHandler) ListTimelineEvents(
	_ context.Context,
	_ generated.ListTimelineEventsRequestObject,
) (generated.ListTimelineEventsResponseObject, error) {
	return nil, notImplementedError()
}
