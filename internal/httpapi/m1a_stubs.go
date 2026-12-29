package httpapi

import (
	"context"

	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
)

func notImplementedError() error {
	return apperr.NotImplemented("NOT_IMPLEMENTED", "This endpoint is not implemented yet.")
}

// GetBootstrapStatus returns 501 until the access domain (B2) is wired.
func (h *apiHandler) GetBootstrapStatus(
	_ context.Context,
	_ generated.GetBootstrapStatusRequestObject,
) (generated.GetBootstrapStatusResponseObject, error) {
	return nil, notImplementedError()
}

// BootstrapAdmin returns 501 until the access domain (B2) is wired.
func (h *apiHandler) BootstrapAdmin(
	_ context.Context,
	_ generated.BootstrapAdminRequestObject,
) (generated.BootstrapAdminResponseObject, error) {
	return nil, notImplementedError()
}

// LoginWithPassword returns 501 until the access domain (B2) is wired.
func (h *apiHandler) LoginWithPassword(
	_ context.Context,
	_ generated.LoginWithPasswordRequestObject,
) (generated.LoginWithPasswordResponseObject, error) {
	return nil, notImplementedError()
}

// VerifyLoginTotp returns 501 until the access domain (B2) is wired.
func (h *apiHandler) VerifyLoginTotp(
	_ context.Context,
	_ generated.VerifyLoginTotpRequestObject,
) (generated.VerifyLoginTotpResponseObject, error) {
	return nil, notImplementedError()
}

// Logout returns 501 until the access domain (B2) is wired.
func (h *apiHandler) Logout(
	_ context.Context,
	_ generated.LogoutRequestObject,
) (generated.LogoutResponseObject, error) {
	return nil, notImplementedError()
}

// GetAuthMe returns 501 until the access domain (B2) is wired.
func (h *apiHandler) GetAuthMe(
	_ context.Context,
	_ generated.GetAuthMeRequestObject,
) (generated.GetAuthMeResponseObject, error) {
	return nil, notImplementedError()
}

// SetupTotp returns 501 until the access domain (B2) is wired.
func (h *apiHandler) SetupTotp(
	_ context.Context,
	_ generated.SetupTotpRequestObject,
) (generated.SetupTotpResponseObject, error) {
	return nil, notImplementedError()
}

// ConfirmTotp returns 501 until the access domain (B2) is wired.
func (h *apiHandler) ConfirmTotp(
	_ context.Context,
	_ generated.ConfirmTotpRequestObject,
) (generated.ConfirmTotpResponseObject, error) {
	return nil, notImplementedError()
}

// DisableTotp returns 501 until the access domain (B2) is wired.
func (h *apiHandler) DisableTotp(
	_ context.Context,
	_ generated.DisableTotpRequestObject,
) (generated.DisableTotpResponseObject, error) {
	return nil, notImplementedError()
}

// ListAuthSessions returns 501 until the access domain (B2) is wired.
func (h *apiHandler) ListAuthSessions(
	_ context.Context,
	_ generated.ListAuthSessionsRequestObject,
) (generated.ListAuthSessionsResponseObject, error) {
	return nil, notImplementedError()
}

// RevokeAuthSession returns 501 until the access domain (B2) is wired.
func (h *apiHandler) RevokeAuthSession(
	_ context.Context,
	_ generated.RevokeAuthSessionRequestObject,
) (generated.RevokeAuthSessionResponseObject, error) {
	return nil, notImplementedError()
}

// ListWorkspaces returns 501 until the access domain (B2) is wired.
func (h *apiHandler) ListWorkspaces(
	_ context.Context,
	_ generated.ListWorkspacesRequestObject,
) (generated.ListWorkspacesResponseObject, error) {
	return nil, notImplementedError()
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
