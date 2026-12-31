package httpapi

import (
	"context"
	"net/http"
	"strings"

	"solomast/internal/analytics"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

const (
	telemetryIngestIPLimit  = 180
	telemetryIngestKeyLimit = 360
)

type ctxKeyTelemetryOrigin struct{}

// withTelemetryIngestGuard sets no-store, handles browser CORS preflight, and captures
// Origin/Referer headers for per-project allowlist validation on /api/v1/ingest/telemetry.
func withTelemetryIngestGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/ingest/telemetry" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-SoloMast-Telemetry-Key")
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
		ctx := context.WithValue(r.Context(), ctxKeyTelemetryOrigin{}, reqOrigin)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *apiHandler) analyticsService() (*analytics.Service, error) {
	if h.analytics == nil {
		return nil, apperr.Unavailable("ANALYTICS_UNAVAILABLE", "Analytics service is unavailable.", nil)
	}
	return h.analytics, nil
}

func analyticsSourceDTO(s analytics.Source) generated.AnalyticsSource {
	origins := s.AllowedOrigins
	if origins == nil {
		origins = []string{}
	}
	return generated.AnalyticsSource{
		Id:              s.ID,
		WorkspaceId:     s.WorkspaceID.String(),
		ProjectId:       s.ProjectID.String(),
		ProjectName:     s.ProjectName,
		ProjectSlug:     s.ProjectSlug,
		Enabled:         s.Enabled,
		IngestKeyPrefix: s.IngestKeyPrefix,
		DailyLimit:      int(s.DailyLimit),
		RetentionDays:   int(s.RetentionDays),
		AllowedOrigins:  origins,
		EventsToday:     int(s.EventsToday),
		DroppedToday:    int(s.DroppedToday),
		CreatedAt:       s.CreatedAt,
		UpdatedAt:       s.UpdatedAt,
	}
}

// IngestTelemetryEvent ingests one cookie-free product telemetry event authenticated by X-SoloMast-Telemetry-Key.
func (h *apiHandler) IngestTelemetryEvent(
	ctx context.Context,
	req generated.IngestTelemetryEventRequestObject,
) (generated.IngestTelemetryEventResponseObject, error) {
	svc, err := h.analyticsService()
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_BODY", "Request body is required.")
	}
	meta := requestMetaFromContext(ctx)
	if h.analyticsLimiter != nil {
		now := h.clock.Now().UTC()
		if !h.analyticsLimiter.allow("ana:ip:"+meta.IPAddr, telemetryIngestIPLimit, now) {
			return nil, apperr.TooManyRequests("RATE_LIMITED", "Too many telemetry events from this IP.")
		}
		keyHash := crypto.HashToken(strings.TrimSpace(req.Params.XSoloMastTelemetryKey))
		if !h.analyticsLimiter.allow("ana:key:"+keyHash, telemetryIngestKeyLimit, now) {
			return nil, apperr.TooManyRequests("RATE_LIMITED", "Too many telemetry events for this ingest key.")
		}
	}
	reqOrigin, _ := ctx.Value(ctxKeyTelemetryOrigin{}).(string)
	in := analytics.IngestInput{
		EventName:  req.Body.EventName,
		OccurredAt: req.Body.OccurredAt,
	}
	if req.Body.DistinctId != nil {
		in.DistinctID = *req.Body.DistinctId
	}
	if req.Body.SessionId != nil {
		in.SessionID = *req.Body.SessionId
	}
	if req.Body.ReleaseVersion != nil {
		in.ReleaseVersion = *req.Body.ReleaseVersion
	}
	if req.Body.Channel != nil {
		in.Channel = *req.Body.Channel
	}
	if req.Body.Platform != nil {
		in.Platform = analytics.Platform(*req.Body.Platform)
	}
	if req.Body.OsVersion != nil {
		in.OSVersion = *req.Body.OsVersion
	}
	if req.Body.Path != nil {
		in.Path = *req.Body.Path
	}
	if req.Body.Props != nil {
		in.Props = *req.Body.Props
	}
	res, err := svc.IngestTelemetry(ctx, req.Params.XSoloMastTelemetryKey, reqOrigin, in)
	if err != nil {
		return nil, err
	}
	out := generated.IngestTelemetryEvent202JSONResponse{Accepted: res.Accepted}
	if res.EventID != "" {
		eid := res.EventID
		out.EventId = &eid
	}
	if res.Reason != "" {
		reason := res.Reason
		out.Reason = &reason
	}
	return out, nil
}

// GetAnalyticsOverview returns cross-project activity and explicit connection states.
func (h *apiHandler) GetAnalyticsOverview(
	ctx context.Context,
	req generated.GetAnalyticsOverviewRequestObject,
) (generated.GetAnalyticsOverviewResponseObject, error) {
	svc, err := h.analyticsService()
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
	days := 14
	if req.Params.Days != nil {
		days = *req.Params.Days
	}
	ov, err := svc.GetOverview(ctx, actor.UserID, wsID, days)
	if err != nil {
		return nil, err
	}
	rows := make([]generated.AnalyticsProjectOverviewRow, 0, len(ov.Projects))
	for _, p := range ov.Projects {
		rows = append(rows, generated.AnalyticsProjectOverviewRow{
			ProjectId:      p.ProjectID.String(),
			ProjectName:    p.ProjectName,
			ProjectSlug:    p.ProjectSlug,
			Connected:      p.Connected,
			Enabled:        p.Enabled,
			Dau:            p.DAU,
			Wau:            p.WAU,
			EventsInPeriod: p.EventsInPeriod,
			EventsToday:    int(p.EventsToday),
			DroppedToday:   int(p.DroppedToday),
			LatestVersion:  p.LatestVersion,
			OpenErrors:     p.OpenErrors,
			OpenFeedback:   p.OpenFeedback,
		})
	}
	return generated.GetAnalyticsOverview200JSONResponse{
		Days:              ov.Days,
		TotalProjects:     ov.TotalProjects,
		ConnectedProjects: ov.ConnectedProjects,
		TotalDau:          ov.TotalDAU,
		TotalWau:          ov.TotalWAU,
		TotalEvents:       ov.TotalEvents,
		Projects:          rows,
	}, nil
}

// GetProjectAnalyticsSource returns or provisions a project's telemetry source.
func (h *apiHandler) GetProjectAnalyticsSource(
	ctx context.Context,
	req generated.GetProjectAnalyticsSourceRequestObject,
) (generated.GetProjectAnalyticsSourceResponseObject, error) {
	svc, err := h.analyticsService()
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
	out := generated.GetProjectAnalyticsSource200JSONResponse{Source: analyticsSourceDTO(res.Source)}
	if res.IngestKey != "" {
		k := res.IngestKey
		out.IngestKey = &k
	}
	return out, nil
}

// UpdateProjectAnalyticsSource updates telemetry source policy for a project.
func (h *apiHandler) UpdateProjectAnalyticsSource(
	ctx context.Context,
	req generated.UpdateProjectAnalyticsSourceRequestObject,
) (generated.UpdateProjectAnalyticsSourceResponseObject, error) {
	svc, err := h.analyticsService()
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
	in := analytics.UpdateSourceInput{Enabled: req.Body.Enabled}
	if req.Body.DailyLimit != nil {
		if *req.Body.DailyLimit < 100 || *req.Body.DailyLimit > 5000000 {
			return nil, apperr.InvalidArgument("INVALID_DAILY_LIMIT", "Daily limit must be between 100 and 5,000,000.")
		}
		v := int32(*req.Body.DailyLimit) //nolint:gosec // G115: bounds verified directly above
		in.DailyLimit = &v
	}
	if req.Body.RetentionDays != nil {
		if *req.Body.RetentionDays < 7 || *req.Body.RetentionDays > 365 {
			return nil, apperr.InvalidArgument("INVALID_RETENTION", "Retention days must be between 7 and 365.")
		}
		v := int32(*req.Body.RetentionDays) //nolint:gosec // G115: bounds verified directly above
		in.RetentionDays = &v
	}
	if req.Body.AllowedOrigins != nil {
		in.AllowedOrigins = *req.Body.AllowedOrigins
	}
	updated, err := svc.UpdateSource(ctx, actor.UserID, wsID, prjID, in)
	if err != nil {
		return nil, err
	}
	return generated.UpdateProjectAnalyticsSource200JSONResponse{Source: analyticsSourceDTO(updated)}, nil
}

// RotateProjectAnalyticsKey rotates a project's telemetry ingest key.
func (h *apiHandler) RotateProjectAnalyticsKey(
	ctx context.Context,
	req generated.RotateProjectAnalyticsKeyRequestObject,
) (generated.RotateProjectAnalyticsKeyResponseObject, error) {
	svc, err := h.analyticsService()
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
	return generated.RotateProjectAnalyticsKey200JSONResponse{
		Source:    analyticsSourceDTO(res.Source),
		IngestKey: &k,
	}, nil
}

// GetProjectAnalyticsSummary returns daily trends, version adoption share, and breakdowns for a project.
func (h *apiHandler) GetProjectAnalyticsSummary(
	ctx context.Context,
	req generated.GetProjectAnalyticsSummaryRequestObject,
) (generated.GetProjectAnalyticsSummaryResponseObject, error) {
	svc, err := h.analyticsService()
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
	days := 14
	if req.Params.Days != nil {
		days = *req.Params.Days
	}
	sum, err := svc.GetProjectSummary(ctx, actor.UserID, wsID, prjID, days)
	if err != nil {
		return nil, err
	}
	daily := make([]generated.AnalyticsDailyPoint, 0, len(sum.Daily))
	for _, d := range sum.Daily {
		daily = append(daily, generated.AnalyticsDailyPoint{Day: d.Day, ActiveUsers: d.ActiveUsers, Events: d.Events})
	}
	versions := make([]generated.AnalyticsVersionRow, 0, len(sum.Versions))
	for _, v := range sum.Versions {
		versions = append(versions, generated.AnalyticsVersionRow{
			Version:      v.Version,
			Channel:      v.Channel,
			ActiveUsers:  v.ActiveUsers,
			Events:       v.Events,
			SharePercent: v.SharePercent,
			LastSeenAt:   v.LastSeenAt,
		})
	}
	toBreakdown := func(items []analytics.BreakdownItem) []generated.AnalyticsBreakdownItem {
		out := make([]generated.AnalyticsBreakdownItem, 0, len(items))
		for _, it := range items {
			out = append(out, generated.AnalyticsBreakdownItem{Key: it.Key, Events: it.Events, Users: it.Users})
		}
		return out
	}
	return generated.GetProjectAnalyticsSummary200JSONResponse{
		ProjectId:    sum.ProjectID.String(),
		ProjectName:  sum.ProjectName,
		Connected:    sum.Connected,
		Days:         sum.Days,
		Dau:          sum.DAU,
		Wau:          sum.WAU,
		TotalEvents:  sum.TotalEvents,
		OpenErrors:   sum.OpenErrors,
		OpenFeedback: sum.OpenFeedback,
		Daily:        daily,
		Versions:     versions,
		Platforms:    toBreakdown(sum.Platforms),
		TopEvents:    toBreakdown(sum.TopEvents),
		TopPaths:     toBreakdown(sum.TopPaths),
	}, nil
}
