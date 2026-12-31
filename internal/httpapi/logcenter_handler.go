package httpapi

import (
	"context"
	"net/http"
	"strings"

	"solomast/internal/httpapi/generated"
	"solomast/internal/logcenter"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

const (
	logIngestIPLimit  = 180
	logIngestKeyLimit = 360
)

// withLogIngestGuard sets no-store on /api/v1/ingest/logs responses.
func withLogIngestGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/ingest/logs" {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (h *apiHandler) logcenterService() (*logcenter.Service, error) {
	if h.logcenter == nil {
		return nil, apperr.Unavailable("LOGCENTER_UNAVAILABLE", "Log center service is unavailable.", nil)
	}
	return h.logcenter, nil
}

func logSourceDTO(s logcenter.Source) generated.LogSource {
	return generated.LogSource{
		Id:              s.ID,
		WorkspaceId:     s.WorkspaceID.String(),
		ProjectId:       s.ProjectID.String(),
		ProjectName:     s.ProjectName,
		ProjectSlug:     s.ProjectSlug,
		Enabled:         s.Enabled,
		IngestKeyPrefix: s.IngestKeyPrefix,
		DailyLimit:      int(s.DailyLimit),
		RetentionDays:   int(s.RetentionDays),
		EventsToday:     int(s.EventsToday),
		DroppedToday:    int(s.DroppedToday),
		CreatedAt:       s.CreatedAt,
		UpdatedAt:       s.UpdatedAt,
	}
}

// IngestLogsBatch ingests up to 100 structured log records with server-side secret redaction.
func (h *apiHandler) IngestLogsBatch(
	ctx context.Context,
	req generated.IngestLogsBatchRequestObject,
) (generated.IngestLogsBatchResponseObject, error) {
	svc, err := h.logcenterService()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_BODY", "Request body is required.")
	}
	meta := requestMetaFromContext(ctx)
	if h.logcenterLimiter != nil {
		now := h.clock.Now().UTC()
		if !h.logcenterLimiter.allow("log:ip:"+meta.IPAddr, logIngestIPLimit, now) {
			return nil, apperr.TooManyRequests("RATE_LIMITED", "Too many log batches from this IP.")
		}
		keyHash := crypto.HashToken(strings.TrimSpace(req.Params.XSoloMastLogKey))
		if !h.logcenterLimiter.allow("log:key:"+keyHash, logIngestKeyLimit, now) {
			return nil, apperr.TooManyRequests("RATE_LIMITED", "Too many log batches for this ingest key.")
		}
	}
	entries := make([]logcenter.IngestEntryInput, 0, len(req.Body.Entries))
	for _, e := range req.Body.Entries {
		item := logcenter.IngestEntryInput{
			Message:    e.Message,
			OccurredAt: e.OccurredAt,
		}
		if e.Environment != nil {
			item.Environment = *e.Environment
		}
		if e.Service != nil {
			item.Service = *e.Service
		}
		if e.Level != nil {
			item.Level = logcenter.Level(*e.Level)
		}
		if e.TraceId != nil {
			item.TraceID = *e.TraceId
		}
		if e.ReleaseVersion != nil {
			item.ReleaseVersion = *e.ReleaseVersion
		}
		if e.Attrs != nil {
			item.Attrs = *e.Attrs
		}
		entries = append(entries, item)
	}
	res, err := svc.IngestBatch(ctx, req.Params.XSoloMastLogKey, entries)
	if err != nil {
		return nil, err
	}
	return generated.IngestLogsBatch202JSONResponse{
		Accepted: res.Accepted,
		Dropped:  res.Dropped,
		Redacted: res.Redacted,
	}, nil
}

// ListLogSources lists configured log ingest sources in a workspace.
func (h *apiHandler) ListLogSources(
	ctx context.Context,
	req generated.ListLogSourcesRequestObject,
) (generated.ListLogSourcesResponseObject, error) {
	svc, err := h.logcenterService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication is required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	sources, err := svc.ListSources(ctx, actor.UserID, wsID)
	if err != nil {
		return nil, err
	}
	out := make([]generated.LogSource, 0, len(sources))
	for _, s := range sources {
		out = append(out, logSourceDTO(s))
	}
	return generated.ListLogSources200JSONResponse{Items: out}, nil
}

// GetProjectLogSource gets or provisions a project's structured log source.
func (h *apiHandler) GetProjectLogSource(
	ctx context.Context,
	req generated.GetProjectLogSourceRequestObject,
) (generated.GetProjectLogSourceResponseObject, error) {
	svc, err := h.logcenterService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication is required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	prjID, err := id.ParseProject(req.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project ID.")
	}
	res, err := svc.GetOrCreateSource(ctx, actor.UserID, wsID, prjID)
	if err != nil {
		return nil, err
	}
	out := generated.GetProjectLogSource200JSONResponse{Source: logSourceDTO(res.Source)}
	if res.IngestKey != "" {
		k := res.IngestKey
		out.IngestKey = &k
	}
	return out, nil
}

// UpdateProjectLogSource updates retention and quota policy for a project's log source.
func (h *apiHandler) UpdateProjectLogSource(
	ctx context.Context,
	req generated.UpdateProjectLogSourceRequestObject,
) (generated.UpdateProjectLogSourceResponseObject, error) {
	svc, err := h.logcenterService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication is required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	prjID, err := id.ParseProject(req.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project ID.")
	}
	if req.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_BODY", "Request body is required.")
	}
	in := logcenter.UpdateSourceInput{Enabled: req.Body.Enabled}
	if req.Body.DailyLimit != nil {
		if *req.Body.DailyLimit < 100 || *req.Body.DailyLimit > 5000000 {
			return nil, apperr.InvalidArgument("INVALID_DAILY_LIMIT", "Daily limit must be between 100 and 5,000,000.")
		}
		v := int32(*req.Body.DailyLimit) //nolint:gosec // G115: bounds checked directly above
		in.DailyLimit = &v
	}
	if req.Body.RetentionDays != nil {
		if *req.Body.RetentionDays < 1 || *req.Body.RetentionDays > 365 {
			return nil, apperr.InvalidArgument("INVALID_RETENTION", "Retention days must be between 1 and 365.")
		}
		v := int32(*req.Body.RetentionDays) //nolint:gosec // G115: bounds checked directly above
		in.RetentionDays = &v
	}
	updated, err := svc.UpdateSource(ctx, actor.UserID, wsID, prjID, in)
	if err != nil {
		return nil, err
	}
	return generated.UpdateProjectLogSource200JSONResponse{Source: logSourceDTO(updated)}, nil
}

// RotateProjectLogKey rotates a project's structured log ingest key.
func (h *apiHandler) RotateProjectLogKey(
	ctx context.Context,
	req generated.RotateProjectLogKeyRequestObject,
) (generated.RotateProjectLogKeyResponseObject, error) {
	svc, err := h.logcenterService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication is required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	prjID, err := id.ParseProject(req.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project ID.")
	}
	res, err := svc.RotateSourceKey(ctx, actor.UserID, wsID, prjID)
	if err != nil {
		return nil, err
	}
	k := res.IngestKey
	return generated.RotateProjectLogKey200JSONResponse{
		Source:    logSourceDTO(res.Source),
		IngestKey: &k,
	}, nil
}

// QueryWorkspaceLogs searches redacted structured logs with multi-dimensional filtering.
func (h *apiHandler) QueryWorkspaceLogs(
	ctx context.Context,
	req generated.QueryWorkspaceLogsRequestObject,
) (generated.QueryWorkspaceLogsResponseObject, error) {
	svc, err := h.logcenterService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication is required.")
	}
	wsID, err := id.ParseWorkspace(req.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	var f logcenter.QueryFilter
	if req.Params.ProjectId != nil && strings.TrimSpace(*req.Params.ProjectId) != "" {
		pid, perr := id.ParseProject(*req.Params.ProjectId)
		if perr != nil {
			return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project ID.")
		}
		f.ProjectID = &pid
	}
	if req.Params.Level != nil {
		f.Level = string(*req.Params.Level)
	}
	if req.Params.Environment != nil {
		f.Environment = *req.Params.Environment
	}
	if req.Params.Service != nil {
		f.Service = *req.Params.Service
	}
	if req.Params.TraceId != nil {
		f.TraceID = *req.Params.TraceId
	}
	if req.Params.Q != nil {
		f.Query = *req.Params.Q
	}
	if req.Params.Limit != nil {
		f.Limit = *req.Params.Limit
	}
	if req.Params.Offset != nil {
		f.Offset = *req.Params.Offset
	}
	res, err := svc.QueryLogs(ctx, actor.UserID, wsID, f)
	if err != nil {
		return nil, err
	}
	items := make([]generated.LogEntryItem, 0, len(res.Items))
	for _, e := range res.Items {
		attrs := e.Attrs
		if attrs == nil {
			attrs = map[string]any{}
		}
		items = append(items, generated.LogEntryItem{
			Id:             e.ID,
			WorkspaceId:    e.WorkspaceID.String(),
			ProjectId:      e.ProjectID.String(),
			ProjectName:    e.ProjectName,
			Environment:    e.Environment,
			Service:        e.Service,
			Level:          generated.LogLevel(e.Level),
			Message:        e.Message,
			TraceId:        e.TraceID,
			ReleaseVersion: e.ReleaseVersion,
			Attrs:          attrs,
			Redacted:       e.Redacted,
			OccurredAt:     e.OccurredAt,
			ReceivedAt:     e.ReceivedAt,
		})
	}
	return generated.QueryWorkspaceLogs200JSONResponse{
		Items: items,
		Total: res.Total,
		Counts: generated.LogLevelCounts{
			Debug: res.Counts.Debug,
			Info:  res.Counts.Info,
			Warn:  res.Counts.Warn,
			Error: res.Counts.Error,
			Fatal: res.Counts.Fatal,
		},
		Limit:  res.Limit,
		Offset: res.Offset,
	}, nil
}
