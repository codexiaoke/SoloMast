package httpapi

import (
	"context"

	"solomast/internal/agents"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func (h *apiHandler) requireAgentsService() (*agents.Service, error) {
	if h.agents == nil {
		return nil, apperr.Unavailable("AGENTS_UNAVAILABLE", "External agent service is not configured.", nil)
	}
	return h.agents, nil
}

// ListExternalAgents lists workspace external agents along with their project grants and latest report.
func (h *apiHandler) ListExternalAgents(
	ctx context.Context,
	request generated.ListExternalAgentsRequestObject,
) (generated.ListExternalAgentsResponseObject, error) {
	svc, err := h.requireAgentsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}

	list, err := svc.ListAgents(ctx, actor.UserID, wsID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.ExternalAgent, 0, len(list))
	for _, ag := range list {
		items = append(items, toExternalAgentDTO(ag))
	}
	return generated.ListExternalAgents200JSONResponse{Items: items}, nil
}

// CreateExternalAgent registers a new external agent credential and returns its one-time token.
func (h *apiHandler) CreateExternalAgent(
	ctx context.Context,
	request generated.CreateExternalAgentRequestObject,
) (generated.CreateExternalAgentResponseObject, error) {
	svc, err := h.requireAgentsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	var kind agents.Kind
	if request.Body.Kind != nil {
		kind = agents.Kind(*request.Body.Kind)
	}
	var clientType agents.ClientType
	if request.Body.ClientType != nil {
		clientType = agents.ClientType(*request.Body.ClientType)
	}
	var mode agents.PermissionMode
	if request.Body.PermissionMode != nil {
		mode = agents.PermissionMode(*request.Body.PermissionMode)
	}

	var projectIDs []id.ProjectID
	if request.Body.ProjectIds != nil {
		projectIDs = make([]id.ProjectID, 0, len(*request.Body.ProjectIds))
		for _, raw := range *request.Body.ProjectIds {
			parsed, parseErr := id.ParseProject(raw)
			if parseErr != nil {
				return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier in projectIds.")
			}
			projectIDs = append(projectIDs, parsed)
		}
	}

	issued, err := svc.CreateAgent(ctx, agents.CreateAgentInput{
		ActorID:        actor.UserID,
		WorkspaceID:    wsID,
		Name:           request.Body.Name,
		Kind:           kind,
		ClientType:     clientType,
		DeviceLabel:    derefString(request.Body.DeviceLabel),
		PermissionMode: mode,
		AllProjects:    derefBool(request.Body.AllProjects),
		ProjectIDs:     projectIDs,
		ExpiresInHours: request.Body.ExpiresInHours,
		IPAddr:         requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateExternalAgent201JSONResponse{
		Agent: toExternalAgentDTO(issued.Agent),
		Token: issued.Token,
	}, nil
}

// DeleteExternalAgent permanently removes an external agent identity and its grants.
func (h *apiHandler) DeleteExternalAgent(
	ctx context.Context,
	request generated.DeleteExternalAgentRequestObject,
) (generated.DeleteExternalAgentResponseObject, error) {
	svc, err := h.requireAgentsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	agentID, err := id.ParseAgent(request.AgentId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_AGENT_ID", "Invalid agent identifier.")
	}

	if err := svc.DeleteAgent(ctx, actor.UserID, wsID, agentID, requestMetaFromContext(ctx).IPAddr); err != nil {
		return nil, err
	}
	return generated.DeleteExternalAgent204Response{}, nil
}

// RevokeExternalAgent immediately revokes an external agent credential.
func (h *apiHandler) RevokeExternalAgent(
	ctx context.Context,
	request generated.RevokeExternalAgentRequestObject,
) (generated.RevokeExternalAgentResponseObject, error) {
	svc, err := h.requireAgentsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	agentID, err := id.ParseAgent(request.AgentId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_AGENT_ID", "Invalid agent identifier.")
	}

	updated, err := svc.RevokeAgent(ctx, actor.UserID, wsID, agentID, requestMetaFromContext(ctx).IPAddr)
	if err != nil {
		return nil, err
	}
	return generated.RevokeExternalAgent200JSONResponse(toExternalAgentDTO(updated)), nil
}

// RestoreExternalAgent re-enables a previously revoked external agent credential.
func (h *apiHandler) RestoreExternalAgent(
	ctx context.Context,
	request generated.RestoreExternalAgentRequestObject,
) (generated.RestoreExternalAgentResponseObject, error) {
	svc, err := h.requireAgentsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	agentID, err := id.ParseAgent(request.AgentId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_AGENT_ID", "Invalid agent identifier.")
	}

	updated, err := svc.RestoreAgent(ctx, actor.UserID, wsID, agentID, requestMetaFromContext(ctx).IPAddr)
	if err != nil {
		return nil, err
	}
	return generated.RestoreExternalAgent200JSONResponse(toExternalAgentDTO(updated)), nil
}

// RotateExternalAgentToken issues a fresh one-time token and immediately invalidates the old hash.
func (h *apiHandler) RotateExternalAgentToken(
	ctx context.Context,
	request generated.RotateExternalAgentTokenRequestObject,
) (generated.RotateExternalAgentTokenResponseObject, error) {
	svc, err := h.requireAgentsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	agentID, err := id.ParseAgent(request.AgentId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_AGENT_ID", "Invalid agent identifier.")
	}

	issued, err := svc.RotateToken(ctx, actor.UserID, wsID, agentID, requestMetaFromContext(ctx).IPAddr)
	if err != nil {
		return nil, err
	}
	return generated.RotateExternalAgentToken200JSONResponse{
		Agent: toExternalAgentDTO(issued.Agent),
		Token: issued.Token,
	}, nil
}

// ListAgentReports lists recent progress and handover check-in reports for one external agent.
func (h *apiHandler) ListAgentReports(
	ctx context.Context,
	request generated.ListAgentReportsRequestObject,
) (generated.ListAgentReportsResponseObject, error) {
	svc, err := h.requireAgentsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	agentID, err := id.ParseAgent(request.AgentId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_AGENT_ID", "Invalid agent identifier.")
	}

	reports, err := svc.ListReports(ctx, actor.UserID, wsID, agentID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.AgentReport, 0, len(reports))
	for _, r := range reports {
		items = append(items, toAgentReportDTO(r))
	}
	return generated.ListAgentReports200JSONResponse{Items: items}, nil
}

// CreateAgentReport records a progress or handover report under an external agent identity.
func (h *apiHandler) CreateAgentReport(
	ctx context.Context,
	request generated.CreateAgentReportRequestObject,
) (generated.CreateAgentReportResponseObject, error) {
	svc, err := h.requireAgentsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	agentID, err := id.ParseAgent(request.AgentId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_AGENT_ID", "Invalid agent identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	var projectID id.ProjectID
	if request.Body.ProjectId != nil && *request.Body.ProjectId != "" {
		parsed, parseErr := id.ParseProject(*request.Body.ProjectId)
		if parseErr != nil {
			return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
		}
		projectID = parsed
	}
	var status agents.ReportStatus
	if request.Body.Status != nil {
		status = agents.ReportStatus(*request.Body.Status)
	}
	var syncState string
	if request.Body.SyncState != nil {
		syncState = string(*request.Body.SyncState)
	}

	created, err := svc.RecordReport(ctx, agents.CreateReportInput{
		ActorID:      actor.UserID,
		WorkspaceID:  wsID,
		AgentID:      agentID,
		ProjectID:    projectID,
		Status:       status,
		Summary:      request.Body.Summary,
		HandoverNote: derefString(request.Body.HandoverNote),
		Branch:       derefString(request.Body.Branch),
		SyncState:    syncState,
		IPAddr:       requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateAgentReport201JSONResponse(toAgentReportDTO(created)), nil
}

// UpsertAgentProjectGrant authorizes or updates an external agent's access level on a specific project.
func (h *apiHandler) UpsertAgentProjectGrant(
	ctx context.Context,
	request generated.UpsertAgentProjectGrantRequestObject,
) (generated.UpsertAgentProjectGrantResponseObject, error) {
	svc, err := h.requireAgentsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	prjID, err := id.ParseProject(request.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
	}
	agentID, err := id.ParseAgent(request.AgentId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_AGENT_ID", "Invalid agent identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	var grantID id.AgentGrantID
	if request.Body.GrantId != nil {
		grantID, err = id.ParseAgentGrant(*request.Body.GrantId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_AGENT_GRANT_ID", "Invalid project grant identifier.")
		}
	}
	grant, err := svc.UpsertProjectGrant(ctx, agents.UpsertGrantInput{
		GrantID:        grantID,
		KeepExpiry:     derefBool(request.Body.KeepExpiry),
		ActorID:        actor.UserID,
		WorkspaceID:    wsID,
		AgentID:        agentID,
		ProjectID:      prjID,
		PermissionMode: agents.PermissionMode(request.Body.PermissionMode),
		ExpiresInHours: request.Body.ExpiresInHours,
		IPAddr:         requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpsertAgentProjectGrant200JSONResponse(toAgentGrantDTO(grant)), nil
}

// DeleteAgentProjectGrant revokes an external agent's project-specific authorization immediately.
func (h *apiHandler) DeleteAgentProjectGrant(
	ctx context.Context,
	request generated.DeleteAgentProjectGrantRequestObject,
) (generated.DeleteAgentProjectGrantResponseObject, error) {
	svc, err := h.requireAgentsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	prjID, err := id.ParseProject(request.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
	}
	agentID, err := id.ParseAgent(request.AgentId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_AGENT_ID", "Invalid agent identifier.")
	}

	if err := svc.DeleteProjectGrant(ctx, actor.UserID, wsID, agentID, prjID, requestMetaFromContext(ctx).IPAddr); err != nil {
		return nil, err
	}
	return generated.DeleteAgentProjectGrant204Response{}, nil
}

func toExternalAgentDTO(ag agents.Agent) generated.ExternalAgent {
	grants := make([]generated.AgentProjectGrant, 0, len(ag.Grants))
	for _, g := range ag.Grants {
		grants = append(grants, toAgentGrantDTO(g))
	}
	var latest *generated.AgentReport
	if ag.LatestReport != nil {
		r := toAgentReportDTO(*ag.LatestReport)
		latest = &r
	}
	return generated.ExternalAgent{
		Id:             ag.ID.String(),
		WorkspaceId:    ag.WorkspaceID.String(),
		Name:           ag.Name,
		Kind:           generated.AgentKind(ag.Kind),
		ClientType:     generated.AgentClientType(ag.ClientType),
		DeviceLabel:    ag.DeviceLabel,
		PermissionMode: generated.AgentPermissionMode(ag.PermissionMode),
		AllProjects:    ag.AllProjects,
		TokenHint:      ag.TokenHint,
		ExpiresAt:      ag.ExpiresAt,
		RevokedAt:      ag.RevokedAt,
		LastSeenAt:     ag.LastSeenAt,
		Grants:         grants,
		LatestReport:   latest,
		CreatedBy:      ag.CreatedBy.String(),
		CreatedAt:      ag.CreatedAt,
		UpdatedAt:      ag.UpdatedAt,
	}
}

func toAgentGrantDTO(g agents.ProjectGrant) generated.AgentProjectGrant {
	return generated.AgentProjectGrant{
		Id:             g.ID.String(),
		WorkspaceId:    g.WorkspaceID.String(),
		AgentId:        g.AgentID.String(),
		ProjectId:      g.ProjectID.String(),
		PermissionMode: generated.AgentPermissionMode(g.PermissionMode),
		ExpiresAt:      g.ExpiresAt,
		CreatedAt:      g.CreatedAt,
	}
}

func toAgentReportDTO(r agents.Report) generated.AgentReport {
	var prjID *string
	if !r.ProjectID.IsZero() {
		s := r.ProjectID.String()
		prjID = &s
	}
	var work *string
	if r.WorkItemID != "" {
		work = &r.WorkItemID
	}
	return generated.AgentReport{
		WorkItemId: work, DependsOn: &r.DependsOn, Files: &r.Files, Artifacts: &r.Artifacts,
		Id:           r.ID.String(),
		WorkspaceId:  r.WorkspaceID.String(),
		AgentId:      r.AgentID.String(),
		ProjectId:    prjID,
		Status:       generated.AgentReportStatus(r.Status),
		Summary:      r.Summary,
		HandoverNote: r.HandoverNote,
		Branch:       r.Branch,
		SyncState:    generated.ProjectSourceSyncState(r.SyncState),
		CreatedAt:    r.CreatedAt,
	}
}

// GetProjectAgentActivity serves the project timeline without workspace-wide latest reports.
func (h *apiHandler) GetProjectAgentActivity(ctx context.Context, req generated.GetProjectAgentActivityRequestObject) (generated.GetProjectAgentActivityResponseObject, error) {
	scope, err := readProjectScope(ctx, req.WorkspaceId, req.ProjectId)
	if err != nil {
		return nil, err
	}
	prjs, err := h.requireProjectsService()
	if err != nil {
		return nil, err
	}
	if _, err = prjs.GetProject(ctx, scope.ActorID, scope.WorkspaceID, scope.ProjectID); err != nil {
		return nil, err
	}
	svc, err := h.requireAgentsService()
	if err != nil {
		return nil, err
	}
	list, reports, err := svc.ProjectActivity(ctx, scope.ActorID, scope.WorkspaceID, scope.ProjectID)
	if err != nil {
		return nil, err
	}
	result := generated.GetProjectAgentActivity200JSONResponse{Agents: make([]generated.ExternalAgent, 0, len(list)), Reports: make([]generated.AgentReport, 0, len(reports))}
	for _, ag := range list {
		result.Agents = append(result.Agents, toExternalAgentDTO(ag))
	}
	for _, r := range reports {
		result.Reports = append(result.Reports, toAgentReportDTO(r))
	}
	return result, nil
}
