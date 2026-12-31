package httpapi

import (
	"context"
	"net/http"
	"strings"

	"solomast/internal/errtrack"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

const (
	errorIngestIPLimit  = 60
	errorIngestKeyLimit = 120
)

type ctxKeyIngestOrigin struct{}

// withErrorIngestGuard sets no-store, handles CORS preflight for browser SDKs,
// and captures Origin/Referer headers for strict per-project allowlist validation.
func withErrorIngestGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/ingest/errors" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-SoloMast-Error-Key")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		reqOrigin := origin
		if reqOrigin == "" {
			reqOrigin = strings.TrimSpace(r.Header.Get("Referer"))
		}
		ctx := context.WithValue(r.Context(), ctxKeyIngestOrigin{}, reqOrigin)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *apiHandler) errtrackService() (*errtrack.Service, error) {
	if h.errtrack == nil {
		return nil, apperr.Unavailable("ERRTRACK_UNAVAILABLE", "Error tracking service is unavailable.", nil)
	}
	return h.errtrack, nil
}

func errorSourceDTO(s errtrack.Source) generated.ErrorSource {
	origins := s.AllowedOrigins
	if origins == nil {
		origins = []string{}
	}
	return generated.ErrorSource{
		Id:                 s.ID,
		WorkspaceId:        s.WorkspaceID.String(),
		ProjectId:          s.ProjectID.String(),
		ProjectName:        s.ProjectName,
		ProjectSlug:        s.ProjectSlug,
		Enabled:            s.Enabled,
		IngestKeyPrefix:    s.IngestKeyPrefix,
		DailyLimit:         int(s.DailyLimit),
		RetentionDays:      int(s.RetentionDays),
		SampleRate:         s.SampleRate,
		NotifyOnNew:        s.NotifyOnNew,
		NotifyOnRegression: s.NotifyOnRegression,
		AllowedOrigins:     origins,
		EventsToday:        int(s.EventsToday),
		DroppedToday:       int(s.DroppedToday),
		CreatedAt:          s.CreatedAt,
		UpdatedAt:          s.UpdatedAt,
	}
}

func errorIssueDTO(i errtrack.Issue) generated.ErrorIssue {
	out := generated.ErrorIssue{
		Id:                 i.ID,
		WorkspaceId:        i.WorkspaceID.String(),
		ProjectId:          i.ProjectID.String(),
		ProjectName:        i.ProjectName,
		ProjectSlug:        i.ProjectSlug,
		ShortCode:          i.ShortCode,
		ExceptionType:      i.ExceptionType,
		Title:              i.Title,
		Culprit:            i.Culprit,
		Level:              generated.ErrorLevel(i.Level),
		Platform:           generated.ErrorPlatform(i.Platform),
		Environment:        i.Environment,
		Status:             generated.ErrorIssueStatus(i.Status),
		IsTest:             i.IsTest,
		EventCount:         i.EventCount,
		AffectedUsersKnown: i.AffectedUsersKnown,
		AffectedUsersCount: i.AffectedUsersCount,
		FirstRelease:       i.FirstRelease,
		LastRelease:        i.LastRelease,
		ResolvedRelease:    i.ResolvedRelease,
		LinkedCommit:       i.LinkedCommit,
		Notes:              i.Notes,
		FirstSeenAt:        i.FirstSeenAt,
		LastSeenAt:         i.LastSeenAt,
		CreatedAt:          i.CreatedAt,
		UpdatedAt:          i.UpdatedAt,
	}
	if i.LinkedWorkItemID != nil {
		s := i.LinkedWorkItemID.String()
		out.LinkedWorkItemId = &s
	}
	return out
}

func errorEventDTO(e errtrack.Event) generated.ErrorEvent {
	tags := e.Tags
	if tags == nil {
		tags = map[string]string{}
	}
	ctxMap := e.Context
	if ctxMap == nil {
		ctxMap = map[string]any{}
	}
	out := generated.ErrorEvent{
		Id:             e.ID,
		IssueId:        e.IssueID,
		ExceptionType:  e.ExceptionType,
		Message:        e.Message,
		StackTrace:     e.StackTrace,
		Level:          generated.ErrorLevel(e.Level),
		Platform:       generated.ErrorPlatform(e.Platform),
		Environment:    e.Environment,
		ReleaseVersion: e.ReleaseVersion,
		Channel:        e.Channel,
		Tags:           tags,
		Context:        ctxMap,
		IsTest:         e.IsTest,
		OccurredAt:     e.OccurredAt,
		ReceivedAt:     e.ReceivedAt,
	}
	if e.ClientEventID != "" {
		cid := e.ClientEventID
		out.ClientEventId = &cid
	}
	return out
}

// IngestErrorEvent accepts an external SDK or HTTP error event authenticated by X-SoloMast-Error-Key.
func (h *apiHandler) IngestErrorEvent(ctx context.Context, req generated.IngestErrorEventRequestObject) (generated.IngestErrorEventResponseObject, error) {
	svc, err := h.errtrackService()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	now := h.clock.Now()
	ip := requestMetaFromContext(ctx).IPAddr
	// Enforce per-IP and per-key burst limits in memory before querying PostgreSQL.
	if h.errtrackLimiter != nil {
		if !h.errtrackLimiter.allow("err_ip:"+ip, errorIngestIPLimit, now) {
			return nil, &apperr.Error{
				Kind:      apperr.KindTooManyRequests,
				Code:      "RATE_LIMITED",
				Message:   "Too many error reports from this client. Please slow down.",
				Retryable: true,
			}
		}
		if key := strings.TrimSpace(req.Params.XSoloMastErrorKey); key != "" {
			if !h.errtrackLimiter.allow("err_key:"+crypto.HashToken(key), errorIngestKeyLimit, now) {
				return nil, &apperr.Error{
					Kind:      apperr.KindTooManyRequests,
					Code:      "RATE_LIMITED",
					Message:   "Project error ingestion rate limit exceeded.",
					Retryable: true,
				}
			}
		}
	}
	var level errtrack.Level
	if req.Body.Level != nil {
		level = errtrack.Level(*req.Body.Level)
	}
	var platform errtrack.Platform
	if req.Body.Platform != nil {
		platform = errtrack.Platform(*req.Body.Platform)
	}
	var tags map[string]string
	if req.Body.Tags != nil {
		tags = *req.Body.Tags
	}
	var ctxMap map[string]any
	if req.Body.Context != nil {
		ctxMap = *req.Body.Context
	}
	reqOrigin, _ := ctx.Value(ctxKeyIngestOrigin{}).(string)
	res, err := svc.Ingest(ctx, errtrack.IngestInput{
		IngestKey:      req.Params.XSoloMastErrorKey,
		RequestOrigin:  reqOrigin,
		ClientEventID:  derefString(req.Body.ClientEventId),
		ExceptionType:  derefString(req.Body.ExceptionType),
		Message:        req.Body.Message,
		StackTrace:     derefString(req.Body.StackTrace),
		Culprit:        derefString(req.Body.Culprit),
		Level:          level,
		Platform:       platform,
		Environment:    derefString(req.Body.Environment),
		ReleaseVersion: derefString(req.Body.ReleaseVersion),
		Channel:        derefString(req.Body.Channel),
		UserID:         derefString(req.Body.UserId),
		Tags:           tags,
		Context:        ctxMap,
		OccurredAt:     req.Body.OccurredAt,
	})
	if err != nil {
		return nil, err
	}
	return generated.IngestErrorEvent201JSONResponse{
		EventId:      res.EventID,
		IssueId:      res.IssueID,
		ShortCode:    res.ShortCode,
		Deduplicated: res.Deduplicated,
		IsNewIssue:   res.IsNewIssue,
		Regressed:    res.Regressed,
	}, nil
}

// ListErrorSources lists project error collection sources inside a workspace.
func (h *apiHandler) ListErrorSources(ctx context.Context, req generated.ListErrorSourcesRequestObject) (generated.ListErrorSourcesResponseObject, error) {
	svc, err := h.errtrackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	sources, err := svc.ListSources(ctx, actor.UserID, wsID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.ErrorSource, len(sources))
	for i, s := range sources {
		items[i] = errorSourceDTO(s)
	}
	return generated.ListErrorSources200JSONResponse{Items: items}, nil
}

// UpsertErrorSource enables or updates error tracking settings for a project.
func (h *apiHandler) UpsertErrorSource(ctx context.Context, req generated.UpsertErrorSourceRequestObject) (generated.UpsertErrorSourceResponseObject, error) {
	svc, err := h.errtrackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	prjID, err := id.ParseProject(req.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project.")
	}
	if req.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	notifyNew := true
	if req.Body.NotifyOnNew != nil {
		notifyNew = *req.Body.NotifyOnNew
	}
	notifyReg := true
	if req.Body.NotifyOnRegression != nil {
		notifyReg = *req.Body.NotifyOnRegression
	}
	var sampleRate float64
	if req.Body.SampleRate != nil {
		sampleRate = *req.Body.SampleRate
	}
	var allowedOrigins []string
	if req.Body.AllowedOrigins != nil {
		allowedOrigins = *req.Body.AllowedOrigins
	}
	res, err := svc.UpsertSource(ctx, errtrack.UpsertSourceInput{
		WorkspaceID:        wsID,
		ProjectID:          prjID,
		ActorID:            actor.UserID,
		Enabled:            req.Body.Enabled,
		DailyLimit:         clampInt32(derefInt(req.Body.DailyLimit)),
		RetentionDays:      clampInt32(derefInt(req.Body.RetentionDays)),
		SampleRate:         sampleRate,
		NotifyOnNew:        notifyNew,
		NotifyOnRegression: notifyReg,
		AllowedOrigins:     allowedOrigins,
	})
	if err != nil {
		return nil, err
	}
	resp := generated.UpsertErrorSourceResponse{Source: errorSourceDTO(res.Source)}
	if res.IngestKey != "" {
		k := res.IngestKey
		resp.IngestKey = &k
	}
	return generated.UpsertErrorSource200JSONResponse(resp), nil
}

// RotateErrorSourceKey rotates a project's error ingestion key.
func (h *apiHandler) RotateErrorSourceKey(ctx context.Context, req generated.RotateErrorSourceKeyRequestObject) (generated.RotateErrorSourceKeyResponseObject, error) {
	svc, err := h.errtrackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	prjID, err := id.ParseProject(req.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project.")
	}
	res, err := svc.RotateSourceKey(ctx, actor.UserID, wsID, prjID)
	if err != nil {
		return nil, err
	}
	k := res.IngestKey
	return generated.RotateErrorSourceKey200JSONResponse{
		Source:    errorSourceDTO(res.Source),
		IngestKey: &k,
	}, nil
}

// SendTestErrorEvent triggers a marked synthetic test error event for a project.
func (h *apiHandler) SendTestErrorEvent(ctx context.Context, req generated.SendTestErrorEventRequestObject) (generated.SendTestErrorEventResponseObject, error) {
	svc, err := h.errtrackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	prjID, err := id.ParseProject(req.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project.")
	}
	res, err := svc.SendTestEvent(ctx, actor.UserID, wsID, prjID)
	if err != nil {
		return nil, err
	}
	return generated.SendTestErrorEvent201JSONResponse{
		EventId:      res.EventID,
		IssueId:      res.IssueID,
		ShortCode:    res.ShortCode,
		Deduplicated: res.Deduplicated,
		IsNewIssue:   res.IsNewIssue,
		Regressed:    res.Regressed,
	}, nil
}

// ListErrorIssues lists filtered error issues and workspace stats.
func (h *apiHandler) ListErrorIssues(ctx context.Context, req generated.ListErrorIssuesRequestObject) (generated.ListErrorIssuesResponseObject, error) {
	svc, err := h.errtrackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	filter := errtrack.ListIssuesFilter{
		WorkspaceID: wsID,
		Environment: derefString(req.Params.Environment),
		Release:     derefString(req.Params.Release),
		Query:       derefString(req.Params.Q),
		IncludeTest: derefBool(req.Params.IncludeTest),
		Limit:       derefInt(req.Params.Limit),
		Offset:      derefInt(req.Params.Offset),
	}
	if req.Params.ProjectId != nil && strings.TrimSpace(*req.Params.ProjectId) != "" {
		prjID, pErr := id.ParseProject(*req.Params.ProjectId)
		if pErr != nil {
			return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project filter.")
		}
		filter.ProjectID = &prjID
	}
	if req.Params.Status != nil {
		st := errtrack.Status(*req.Params.Status)
		filter.Status = &st
	}
	if req.Params.Level != nil {
		lv := errtrack.Level(*req.Params.Level)
		filter.Level = &lv
	}
	if req.Params.Platform != nil {
		pl := errtrack.Platform(*req.Params.Platform)
		filter.Platform = &pl
	}
	page, err := svc.ListIssues(ctx, actor.UserID, filter)
	if err != nil {
		return nil, err
	}
	items := make([]generated.ErrorIssue, len(page.Items))
	for i, item := range page.Items {
		items[i] = errorIssueDTO(item)
	}
	return generated.ListErrorIssues200JSONResponse{
		Items:  items,
		Total:  page.Total,
		Limit:  page.Limit,
		Offset: page.Offset,
		Stats: generated.ErrorSummaryStats{
			OpenCount:      page.Stats.OpenCount,
			RegressedCount: page.Stats.RegressedCount,
			Events24h:      page.Stats.Events24h,
			DroppedToday:   page.Stats.DroppedToday,
		},
	}, nil
}

// GetErrorIssue returns an aggregated error issue along with recent sanitized occurrences.
func (h *apiHandler) GetErrorIssue(ctx context.Context, req generated.GetErrorIssueRequestObject) (generated.GetErrorIssueResponseObject, error) {
	svc, err := h.errtrackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	detail, err := svc.GetIssue(ctx, actor.UserID, wsID, req.IssueId)
	if err != nil {
		return nil, err
	}
	events := make([]generated.ErrorEvent, len(detail.Events))
	for i, ev := range detail.Events {
		events[i] = errorEventDTO(ev)
	}
	return generated.GetErrorIssue200JSONResponse{
		Issue:  errorIssueDTO(detail.Issue),
		Events: events,
	}, nil
}

// UpdateErrorIssue updates triage status, resolved release, linked commit, or notes.
func (h *apiHandler) UpdateErrorIssue(ctx context.Context, req generated.UpdateErrorIssueRequestObject) (generated.UpdateErrorIssueResponseObject, error) {
	svc, err := h.errtrackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	if req.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	in := errtrack.UpdateIssueInput{
		WorkspaceID:     wsID,
		ActorID:         actor.UserID,
		IssueID:         req.IssueId,
		ResolvedRelease: req.Body.ResolvedRelease,
		LinkedCommit:    req.Body.LinkedCommit,
		Notes:           req.Body.Notes,
	}
	if req.Body.Status != nil {
		st := errtrack.Status(*req.Body.Status)
		in.Status = &st
	}
	updated, err := svc.UpdateIssue(ctx, in)
	if err != nil {
		return nil, err
	}
	return generated.UpdateErrorIssue200JSONResponse(errorIssueDTO(updated)), nil
}

// DeleteErrorIssue deletes an error issue and its occurrences inside a workspace.
func (h *apiHandler) DeleteErrorIssue(ctx context.Context, req generated.DeleteErrorIssueRequestObject) (generated.DeleteErrorIssueResponseObject, error) {
	svc, err := h.errtrackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	if err := svc.DeleteIssue(ctx, actor.UserID, wsID, req.IssueId); err != nil {
		return nil, err
	}
	return generated.DeleteErrorIssue204Response{}, nil
}

// ConvertErrorToTask converts an error issue into a linked project work item.
func (h *apiHandler) ConvertErrorToTask(ctx context.Context, req generated.ConvertErrorToTaskRequestObject) (generated.ConvertErrorToTaskResponseObject, error) {
	svc, err := h.errtrackService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	var priority string
	if req.Body != nil && req.Body.Priority != nil {
		priority = string(*req.Body.Priority)
	}
	updated, err := svc.ConvertToTask(ctx, errtrack.ConvertTaskInput{
		WorkspaceID: wsID,
		ActorID:     actor.UserID,
		IssueID:     req.IssueId,
		Priority:    priority,
	})
	if err != nil {
		return nil, err
	}
	return generated.ConvertErrorToTask200JSONResponse(errorIssueDTO(updated)), nil
}

func clampInt32(v int) int32 {
	if v < 0 {
		return 0
	}
	if v > 1<<31-1 {
		return 1<<31 - 1
	}
	return int32(v)
}
