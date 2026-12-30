package httpapi

import (
	"context"

	"solomast/internal/harness"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// StartIdeaResearch enqueues a background read-only cloud research job and returns 202 Accepted.
func (h *apiHandler) StartIdeaResearch(
	ctx context.Context,
	request generated.StartIdeaResearchRequestObject,
) (generated.StartIdeaResearchResponseObject, error) {
	svc, err := h.requireHarnessService()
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
	ideaID, err := id.ParseIdea(request.IdeaId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_IDEA_ID", "Invalid idea identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	modelID, err := id.ParseModel(request.Body.ModelId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_MODEL_ID", "Invalid model identifier.")
	}

	var sessionID id.ConversationID
	if request.Body.SessionId != nil && *request.Body.SessionId != "" {
		sessionID, err = id.ParseConversation(*request.Body.SessionId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_SESSION_ID", "Invalid harness session identifier.")
		}
	}

	var mode harness.ResearchMode
	if request.Body.Mode != nil {
		mode = harness.ResearchMode(*request.Body.Mode)
	}

	res, err := svc.StartIdeaResearch(ctx, harness.StartResearchInput{
		ActorID:        actor.UserID,
		WorkspaceID:    wsID,
		IdeaID:         ideaID,
		ModelID:        modelID,
		SessionID:      sessionID,
		Mode:           mode,
		Topic:          derefString(request.Body.Topic),
		Question:       request.Body.Question,
		MaxSteps:       derefInt(request.Body.MaxSteps),
		MaxTokens:      derefInt(request.Body.MaxTokens),
		TimeoutSeconds: derefInt(request.Body.TimeoutSeconds),
	})
	if err != nil {
		return nil, err
	}
	return generated.StartIdeaResearch202JSONResponse{
		TaskId:      res.TaskID.String(),
		OperationId: res.OperationID.String(),
		SessionId:   res.SessionID.String(),
		StatusUrl:   res.StatusURL,
	}, nil
}

// ListIdeaResearchReports returns saved cited Markdown research reports for an idea.
func (h *apiHandler) ListIdeaResearchReports(
	ctx context.Context,
	request generated.ListIdeaResearchReportsRequestObject,
) (generated.ListIdeaResearchReportsResponseObject, error) {
	svc, err := h.requireHarnessService()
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
	ideaID, err := id.ParseIdea(request.IdeaId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_IDEA_ID", "Invalid idea identifier.")
	}

	reports, err := svc.ListIdeaResearchReports(ctx, actor.UserID, wsID, ideaID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.IdeaResearchReport, 0, len(reports))
	for _, r := range reports {
		items = append(items, toIdeaResearchReportDTO(r))
	}
	return generated.ListIdeaResearchReports200JSONResponse{Items: items}, nil
}

// GetIdeaResearchReport returns one cited Markdown research report for an idea.
func (h *apiHandler) GetIdeaResearchReport(
	ctx context.Context,
	request generated.GetIdeaResearchReportRequestObject,
) (generated.GetIdeaResearchReportResponseObject, error) {
	svc, err := h.requireHarnessService()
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
	ideaID, err := id.ParseIdea(request.IdeaId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_IDEA_ID", "Invalid idea identifier.")
	}
	reportID, err := id.ParseReport(request.ReportId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_REPORT_ID", "Invalid report identifier.")
	}

	report, err := svc.GetIdeaResearchReport(ctx, actor.UserID, wsID, ideaID, reportID)
	if err != nil {
		return nil, err
	}
	return generated.GetIdeaResearchReport200JSONResponse(toIdeaResearchReportDTO(report)), nil
}

// ListHarnessSessions lists private cloud Harness sessions owned by the caller.
func (h *apiHandler) ListHarnessSessions(
	ctx context.Context,
	request generated.ListHarnessSessionsRequestObject,
) (generated.ListHarnessSessionsResponseObject, error) {
	svc, err := h.requireHarnessService()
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

	sessions, err := svc.ListSessions(ctx, actor.UserID, wsID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.HarnessSession, 0, len(sessions))
	for _, s := range sessions {
		items = append(items, toHarnessSessionDTO(s))
	}
	return generated.ListHarnessSessions200JSONResponse{Items: items}, nil
}

// CreateHarnessSession creates a private cloud Harness conversation bound to a model.
func (h *apiHandler) CreateHarnessSession(
	ctx context.Context,
	request generated.CreateHarnessSessionRequestObject,
) (generated.CreateHarnessSessionResponseObject, error) {
	svc, err := h.requireHarnessService()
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
	modelID, err := id.ParseModel(request.Body.ModelId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_MODEL_ID", "Invalid model identifier.")
	}

	var ideaID id.IdeaID
	if request.Body.IdeaId != nil && *request.Body.IdeaId != "" {
		ideaID, err = id.ParseIdea(*request.Body.IdeaId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_IDEA_ID", "Invalid idea identifier.")
		}
	}
	var projectID id.ProjectID
	if request.Body.ProjectId != nil && *request.Body.ProjectId != "" {
		projectID, err = id.ParseProject(*request.Body.ProjectId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
		}
	}

	created, err := svc.CreateSession(ctx, harness.CreateSessionInput{
		ActorID:     actor.UserID,
		WorkspaceID: wsID,
		Title:       derefString(request.Body.Title),
		ModelID:     modelID,
		IdeaID:      ideaID,
		ProjectID:   projectID,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateHarnessSession201JSONResponse(toHarnessSessionDTO(created)), nil
}

// GetHarnessSession returns a private Harness session and its persisted messages.
func (h *apiHandler) GetHarnessSession(
	ctx context.Context,
	request generated.GetHarnessSessionRequestObject,
) (generated.GetHarnessSessionResponseObject, error) {
	svc, err := h.requireHarnessService()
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
	sessionID, err := id.ParseConversation(request.SessionId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_SESSION_ID", "Invalid harness session identifier.")
	}

	detail, err := svc.GetSession(ctx, actor.UserID, wsID, sessionID)
	if err != nil {
		return nil, err
	}
	msgs := make([]generated.HarnessMessage, 0, len(detail.Messages))
	for _, m := range detail.Messages {
		msgs = append(msgs, toHarnessMessageDTO(m))
	}
	return generated.GetHarnessSession200JSONResponse{
		Session:  toHarnessSessionDTO(detail.Session),
		Messages: msgs,
	}, nil
}

// SendHarnessMessage executes one read-only analysis turn in a private Harness session.
func (h *apiHandler) SendHarnessMessage(
	ctx context.Context,
	request generated.SendHarnessMessageRequestObject,
) (generated.SendHarnessMessageResponseObject, error) {
	svc, err := h.requireHarnessService()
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
	sessionID, err := id.ParseConversation(request.SessionId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_SESSION_ID", "Invalid harness session identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	res, err := svc.SendMessage(ctx, harness.SendMessageInput{
		ActorID:     actor.UserID,
		WorkspaceID: wsID,
		SessionID:   sessionID,
		Content:     request.Body.Content,
		Pinned:      derefBool(request.Body.Pinned),
		MaxSteps:    derefInt(request.Body.MaxSteps),
		MaxTokens:   derefInt(request.Body.MaxTokens),
	})
	if err != nil {
		return nil, err
	}
	return generated.SendHarnessMessage200JSONResponse{
		Session:          toHarnessSessionDTO(res.Session),
		UserMessage:      toHarnessMessageDTO(res.UserMessage),
		AssistantMessage: toHarnessMessageDTO(res.AssistantMessage),
		StopReason:       generated.ResearchStopReason(res.StopReason),
		AutoCompacted:    res.AutoCompacted,
	}, nil
}

// SwitchHarnessSessionModel manually switches the active model on a session while preserving context.
func (h *apiHandler) SwitchHarnessSessionModel(
	ctx context.Context,
	request generated.SwitchHarnessSessionModelRequestObject,
) (generated.SwitchHarnessSessionModelResponseObject, error) {
	svc, err := h.requireHarnessService()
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
	sessionID, err := id.ParseConversation(request.SessionId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_SESSION_ID", "Invalid harness session identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	modelID, err := id.ParseModel(request.Body.ModelId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_MODEL_ID", "Invalid model identifier.")
	}

	updated, err := svc.SwitchSessionModel(ctx, actor.UserID, wsID, sessionID, modelID)
	if err != nil {
		return nil, err
	}
	return generated.SwitchHarnessSessionModel200JSONResponse(toHarnessSessionDTO(updated)), nil
}

// CompactHarnessSession manually compacts older unpinned messages into a summary.
func (h *apiHandler) CompactHarnessSession(
	ctx context.Context,
	request generated.CompactHarnessSessionRequestObject,
) (generated.CompactHarnessSessionResponseObject, error) {
	svc, err := h.requireHarnessService()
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
	sessionID, err := id.ParseConversation(request.SessionId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_SESSION_ID", "Invalid harness session identifier.")
	}

	keepRecent := 0
	if request.Body != nil {
		keepRecent = derefInt(request.Body.KeepRecentMessages)
	}

	updated, err := svc.CompactSession(ctx, actor.UserID, wsID, sessionID, keepRecent)
	if err != nil {
		return nil, err
	}
	return generated.CompactHarnessSession200JSONResponse(toHarnessSessionDTO(updated)), nil
}

func toIdeaResearchReportDTO(r harness.ResearchReport) generated.IdeaResearchReport {
	sources := make([]generated.ResearchSource, 0, len(r.Sources))
	for _, src := range r.Sources {
		sources = append(sources, generated.ResearchSource{
			Title:   src.Title,
			Url:     src.URL,
			Snippet: src.Snippet,
		})
	}
	openQs := r.OpenQuestions
	if openQs == nil {
		openQs = []string{}
	}
	var sessID, taskID, opID *string
	if !r.SessionID.IsZero() {
		s := r.SessionID.String()
		sessID = &s
	}
	if !r.TaskID.IsZero() {
		s := r.TaskID.String()
		taskID = &s
	}
	if !r.OperationID.IsZero() {
		s := r.OperationID.String()
		opID = &s
	}
	return generated.IdeaResearchReport{
		Id:            r.ID.String(),
		WorkspaceId:   r.WorkspaceID.String(),
		IdeaId:        r.IdeaID.String(),
		SessionId:     sessID,
		TaskId:        taskID,
		OperationId:   opID,
		ActorId:       r.ActorID.String(),
		ModelId:       r.ModelID.String(),
		Mode:          generated.ResearchMode(r.Mode),
		Topic:         r.Topic,
		Question:      r.Question,
		Summary:       r.Summary,
		MarkdownBody:  r.MarkdownBody,
		Sources:       sources,
		OpenQuestions: openQs,
		StopReason:    generated.ResearchStopReason(r.StopReason),
		CreatedAt:     r.CreatedAt,
	}
}

func toHarnessSessionDTO(s harness.Session) generated.HarnessSession {
	var ideaID, prjID *string
	if !s.IdeaID.IsZero() {
		v := s.IdeaID.String()
		ideaID = &v
	}
	if !s.ProjectID.IsZero() {
		v := s.ProjectID.String()
		prjID = &v
	}
	return generated.HarnessSession{
		Id:                 s.ID.String(),
		WorkspaceId:        s.WorkspaceID.String(),
		OwnerUserId:        s.OwnerUserID.String(),
		Title:              s.Title,
		ModelId:            s.ModelID.String(),
		IdeaId:             ideaID,
		ProjectId:          prjID,
		CompactedSummary:   s.CompactedSummary,
		CompactedBeforeSeq: int(s.CompactedBeforeSeq),
		TotalTokens:        int(s.TotalTokens),
		CreatedAt:          s.CreatedAt,
		UpdatedAt:          s.UpdatedAt,
	}
}

func toHarnessMessageDTO(m harness.SessionMessage) generated.HarnessMessage {
	meta := m.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	var modelID *string
	if !m.ModelID.IsZero() {
		v := m.ModelID.String()
		modelID = &v
	}
	return generated.HarnessMessage{
		Id:            m.ID.String(),
		SessionId:     m.SessionID.String(),
		Seq:           int(m.Seq),
		Role:          generated.HarnessMessageRole(m.Role),
		Content:       m.Content,
		ToolName:      m.ToolName,
		ToolCallId:    m.ToolCallID,
		ModelId:       modelID,
		Pinned:        m.Pinned,
		TokenEstimate: int(m.TokenEstimate),
		Metadata:      meta,
		CreatedAt:     m.CreatedAt,
	}
}
