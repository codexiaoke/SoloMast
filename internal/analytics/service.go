package analytics

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

const (
	defaultDailyLimit    = 50000
	minDailyLimit        = 100
	maxDailyLimit        = 5000000
	defaultRetentionDays = 90
	minRetentionDays     = 7
	maxRetentionDays     = 365
	maxAllowedOrigins    = 16
	maxEventNameLen      = 64
	maxVersionLen        = 64
	maxChannelLen        = 32
	maxOSVersionLen      = 64
	maxPathLen           = 256
	maxPropEntries       = 16
	maxPropValueRunes    = 256
	maxFutureSkew        = 15 * time.Minute
	maxPastAge           = 30 * 24 * time.Hour
)

var (
	eventNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/-]{0,63}$`)
	sensitiveKeys    = []string{
		"password", "passwd", "secret", "token", "apikey", "api_key",
		"authorization", "cookie", "email", "phone", "mobile", "ssn",
		"credential", "jwt", "bearer", "private_key",
	}
)

// Service coordinates cookie-free product telemetry ingestion and analytics dashboards.
type Service struct {
	store      Store
	access     AccessChecker
	clock      clock.Clock
	healthLink HealthLinkProvider
}

// New constructs an analytics Service with explicit dependencies.
func New(store Store, access AccessChecker, clk clock.Clock) (*Service, error) {
	if store == nil {
		return nil, errors.New("analytics store is required")
	}
	if access == nil {
		return nil, errors.New("analytics access checker is required")
	}
	if clk == nil {
		clk = clock.Real()
	}
	return &Service{store: store, access: access, clock: clk}, nil
}

// SetHealthLinkProvider wires an optional read-only callback that enriches project rows
// with open error and feedback counts without cross-module store imports.
func (s *Service) SetHealthLinkProvider(fn HealthLinkProvider) {
	s.healthLink = fn
}

// GetOverview aggregates cross-project telemetry and explicitly marks unconnected projects.
func (s *Service) GetOverview(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, days int) (OverviewSummary, error) {
	if workspaceID.IsZero() {
		return OverviewSummary{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return OverviewSummary{}, err
	}
	days = normalizeDays(days)
	now := s.clock.Now().UTC()
	since := now.Add(-time.Duration(days) * 24 * time.Hour)
	daySince := now.Add(-24 * time.Hour)
	weekSince := now.Add(-7 * 24 * time.Hour)

	projects, err := s.store.ListWorkspaceProjects(ctx, workspaceID)
	if err != nil {
		return OverviewSummary{}, fmt.Errorf("list workspace projects: %w", err)
	}
	sources, err := s.store.ListSources(ctx, workspaceID)
	if err != nil {
		return OverviewSummary{}, fmt.Errorf("list analytics sources: %w", err)
	}
	stats, err := s.store.QueryWorkspaceStats(ctx, workspaceID, since, daySince, weekSince)
	if err != nil {
		return OverviewSummary{}, fmt.Errorf("query workspace analytics: %w", err)
	}

	var healthMap map[id.ProjectID]ProjectHealthCounts
	if s.healthLink != nil {
		if hm, herr := s.healthLink(ctx, workspaceID); herr == nil {
			healthMap = hm
		}
	}

	sourceByProj := make(map[id.ProjectID]Source, len(sources))
	for _, src := range sources {
		sourceByProj[src.ProjectID] = src
	}

	rows := make([]ProjectOverviewRow, 0, len(projects))
	connected := 0
	for _, p := range projects {
		src, hasSrc := sourceByProj[p.ID]
		st := stats.ByProject[p.ID]
		hc := healthMap[p.ID]
		if hasSrc {
			connected++
		}
		rows = append(rows, ProjectOverviewRow{
			ProjectID:      p.ID,
			ProjectName:    p.Name,
			ProjectSlug:    p.Slug,
			Connected:      hasSrc,
			Enabled:        hasSrc && src.Enabled,
			DAU:            st.DAU,
			WAU:            st.WAU,
			EventsInPeriod: st.EventsInPeriod,
			EventsToday:    src.EventsToday,
			DroppedToday:   src.DroppedToday,
			LatestVersion:  st.LatestVersion,
			OpenErrors:     hc.OpenErrors,
			OpenFeedback:   hc.OpenFeedback,
		})
	}

	return OverviewSummary{
		Days:              days,
		TotalProjects:     len(projects),
		ConnectedProjects: connected,
		TotalDAU:          stats.TotalDAU,
		TotalWAU:          stats.TotalWAU,
		TotalEvents:       stats.TotalEvents,
		Projects:          rows,
	}, nil
}

// GetOrCreateSource returns the telemetry source for a project, creating one on first access.
func (s *Service) GetOrCreateSource(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) (SourceWithKey, error) {
	if workspaceID.IsZero() || projectID.IsZero() {
		return SourceWithKey{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and project ID are required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return SourceWithKey{}, err
	}
	proj, err := s.store.GetProjectBrief(ctx, workspaceID, projectID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return SourceWithKey{}, apperr.NotFound("PROJECT_NOT_FOUND", "Project not found.")
		}
		return SourceWithKey{}, fmt.Errorf("get project: %w", err)
	}
	existing, err := s.store.GetSourceByProject(ctx, workspaceID, projectID)
	if err == nil {
		existing.ProjectName = proj.Name
		existing.ProjectSlug = proj.Slug
		return SourceWithKey{Source: existing}, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return SourceWithKey{}, fmt.Errorf("get analytics source: %w", err)
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return SourceWithKey{}, err
	}
	rawKey, keyHash, keyPrefix, err := generateIngestKey()
	if err != nil {
		return SourceWithKey{}, fmt.Errorf("generate telemetry key: %w", err)
	}
	created, err := s.store.UpsertSource(ctx, Source{
		ID:              id.NewAnalyticsSource(),
		WorkspaceID:     workspaceID,
		ProjectID:       projectID,
		Enabled:         true,
		IngestKeyPrefix: keyPrefix,
		DailyLimit:      defaultDailyLimit,
		RetentionDays:   defaultRetentionDays,
		AllowedOrigins:  []string{},
	}, keyHash)
	if err != nil {
		return SourceWithKey{}, fmt.Errorf("create analytics source: %w", err)
	}
	created.ProjectName = proj.Name
	created.ProjectSlug = proj.Slug
	return SourceWithKey{Source: created, IngestKey: rawKey}, nil
}

// UpdateSource updates ingest settings for a project's telemetry source.
func (s *Service) UpdateSource(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID, in UpdateSourceInput) (Source, error) {
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return Source{}, err
	}
	if in.DailyLimit != nil && (*in.DailyLimit < minDailyLimit || *in.DailyLimit > maxDailyLimit) {
		return Source{}, apperr.InvalidArgument("INVALID_DAILY_LIMIT", "Daily limit must be between 100 and 5,000,000.")
	}
	if in.RetentionDays != nil && (*in.RetentionDays < minRetentionDays || *in.RetentionDays > maxRetentionDays) {
		return Source{}, apperr.InvalidArgument("INVALID_RETENTION", "Retention days must be between 7 and 365.")
	}
	if in.AllowedOrigins != nil {
		clean, err := normalizeOrigins(in.AllowedOrigins)
		if err != nil {
			return Source{}, err
		}
		in.AllowedOrigins = clean
	}
	// Ensure source exists before applying updates.
	if _, err := s.GetOrCreateSource(ctx, actorID, workspaceID, projectID); err != nil {
		return Source{}, err
	}
	updated, err := s.store.UpdateSourceConfig(ctx, workspaceID, projectID, in)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Source{}, apperr.NotFound("SOURCE_NOT_FOUND", "Analytics source not found.")
		}
		return Source{}, fmt.Errorf("update analytics source: %w", err)
	}
	return updated, nil
}

// RotateSourceKey replaces a project's telemetry ingest key immediately.
func (s *Service) RotateSourceKey(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) (SourceWithKey, error) {
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return SourceWithKey{}, err
	}
	if _, err := s.GetOrCreateSource(ctx, actorID, workspaceID, projectID); err != nil {
		return SourceWithKey{}, err
	}
	rawKey, keyHash, keyPrefix, err := generateIngestKey()
	if err != nil {
		return SourceWithKey{}, fmt.Errorf("generate telemetry key: %w", err)
	}
	updated, err := s.store.RotateSourceKey(ctx, workspaceID, projectID, keyHash, keyPrefix)
	if err != nil {
		return SourceWithKey{}, fmt.Errorf("rotate analytics key: %w", err)
	}
	return SourceWithKey{Source: updated, IngestKey: rawKey}, nil
}

// GetProjectSummary returns daily trends, version adoption share, and platform/event breakdowns.
func (s *Service) GetProjectSummary(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID, days int) (ProjectSummary, error) {
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return ProjectSummary{}, err
	}
	proj, err := s.store.GetProjectBrief(ctx, workspaceID, projectID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ProjectSummary{}, apperr.NotFound("PROJECT_NOT_FOUND", "Project not found.")
		}
		return ProjectSummary{}, fmt.Errorf("get project: %w", err)
	}
	days = normalizeDays(days)
	now := s.clock.Now().UTC()
	since := now.Add(-time.Duration(days) * 24 * time.Hour)
	daySince := now.Add(-24 * time.Hour)
	weekSince := now.Add(-7 * 24 * time.Hour)

	_, srcErr := s.store.GetSourceByProject(ctx, workspaceID, projectID)
	connected := srcErr == nil

	raw, err := s.store.QueryProjectSummary(ctx, workspaceID, projectID, since, daySince, weekSince)
	if err != nil {
		return ProjectSummary{}, fmt.Errorf("query project analytics: %w", err)
	}

	var openErrors, openFeedback int64
	if s.healthLink != nil {
		if hm, herr := s.healthLink(ctx, workspaceID); herr == nil {
			openErrors = hm[projectID].OpenErrors
			openFeedback = hm[projectID].OpenFeedback
		}
	}

	var versionTotal int64
	for _, v := range raw.Versions {
		versionTotal += v.Events
	}
	versions := make([]VersionHealthRow, 0, len(raw.Versions))
	for _, v := range raw.Versions {
		if versionTotal > 0 {
			v.SharePercent = math.Round((float64(v.Events)/float64(versionTotal))*1000) / 10
		}
		versions = append(versions, v)
	}

	daily := fillDailySeries(raw.Daily, now, days)

	return ProjectSummary{
		ProjectID:    proj.ID,
		ProjectName:  proj.Name,
		Connected:    connected,
		Days:         days,
		DAU:          raw.DAU,
		WAU:          raw.WAU,
		TotalEvents:  raw.TotalEvents,
		OpenErrors:   openErrors,
		OpenFeedback: openFeedback,
		Daily:        daily,
		Versions:     versions,
		Platforms:    nonNilBreakdowns(raw.Platforms),
		TopEvents:    nonNilBreakdowns(raw.TopEvents),
		TopPaths:     nonNilBreakdowns(raw.TopPaths),
	}, nil
}

// IngestTelemetry validates the project telemetry key, strips PII/secrets, hashes
// anonymous user/session identifiers, and stores one cookie-free event.
func (s *Service) IngestTelemetry(ctx context.Context, rawKey, requestOrigin string, in IngestInput) (IngestResult, error) {
	trimmedKey := strings.TrimSpace(rawKey)
	if trimmedKey == "" || !strings.HasPrefix(trimmedKey, "sm_ana_") {
		return IngestResult{}, apperr.Unauthenticated("INVALID_TELEMETRY_KEY", "Invalid telemetry ingest key.")
	}
	src, err := s.store.GetSourceByKeyHash(ctx, crypto.HashToken(trimmedKey))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return IngestResult{}, apperr.Unauthenticated("INVALID_TELEMETRY_KEY", "Invalid telemetry ingest key.")
		}
		return IngestResult{}, fmt.Errorf("lookup analytics source: %w", err)
	}
	if !src.Enabled {
		return IngestResult{Accepted: false, Reason: "source_disabled"}, nil
	}
	if len(src.AllowedOrigins) > 0 && !originAllowed(requestOrigin, src.AllowedOrigins) {
		return IngestResult{}, apperr.Forbidden("ORIGIN_NOT_ALLOWED", "Request origin is not in the project allowlist.")
	}

	now := s.clock.Now().UTC()
	if src.EventsToday >= src.DailyLimit {
		_ = s.store.RecordDropped(ctx, src.ID, now)
		return IngestResult{Accepted: false, Reason: "daily_limit_exceeded"}, nil
	}

	eventName := strings.TrimSpace(in.EventName)
	if eventName == "" || len(eventName) > maxEventNameLen || !eventNamePattern.MatchString(eventName) {
		return IngestResult{}, apperr.InvalidArgument("INVALID_EVENT_NAME", "Event name must match [a-zA-Z0-9._:/-] and be at most 64 characters.")
	}

	occurredAt := now
	if in.OccurredAt != nil && !in.OccurredAt.IsZero() {
		ts := in.OccurredAt.UTC()
		if ts.After(now.Add(maxFutureSkew)) {
			ts = now
		} else if ts.Before(now.Add(-maxPastAge)) {
			ts = now.Add(-maxPastAge)
		}
		occurredAt = ts
	}

	distinctHash := hashIdentifier(src.WorkspaceID.String(), src.ProjectID.String(), in.DistinctID)
	sessionHash := hashIdentifier(src.WorkspaceID.String(), src.ProjectID.String(), in.SessionID)
	if distinctHash == "" && sessionHash != "" {
		distinctHash = sessionHash
	}

	cleanProps := scrubProps(in.Props)
	propsJSON, err := json.Marshal(cleanProps)
	if err != nil {
		return IngestResult{}, fmt.Errorf("marshal telemetry props: %w", err)
	}

	evID := id.NewAnalyticsEvent()
	rec := EventRecord{
		ID:             evID,
		WorkspaceID:    src.WorkspaceID,
		ProjectID:      src.ProjectID,
		SourceID:       src.ID,
		EventName:      eventName,
		DistinctHash:   distinctHash,
		SessionHash:    sessionHash,
		ReleaseVersion: trimRunes(in.ReleaseVersion, maxVersionLen),
		Channel:        normalizeChannel(in.Channel),
		Platform:       normalizePlatform(in.Platform),
		OSVersion:      trimRunes(in.OSVersion, maxOSVersionLen),
		Path:           sanitizePath(in.Path),
		PropsJSON:      propsJSON,
		OccurredAt:     occurredAt,
	}
	if err := s.store.InsertEvent(ctx, rec, now); err != nil {
		return IngestResult{}, fmt.Errorf("insert telemetry event: %w", err)
	}
	return IngestResult{Accepted: true, EventID: evID}, nil
}

func generateIngestKey() (raw, hash, prefix string, err error) {
	buf := make([]byte, 24)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", err
	}
	raw = "sm_ana_" + hex.EncodeToString(buf)
	hash = crypto.HashToken(raw)
	prefix = raw[:15] + "..."
	return raw, hash, prefix, nil
}

func normalizeDays(days int) int {
	switch {
	case days <= 0:
		return 14
	case days > 90:
		return 90
	default:
		return days
	}
}

func normalizeChannel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "beta", "alpha", "nightly", "canary":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "stable"
	}
}

func normalizePlatform(p Platform) Platform {
	switch Platform(strings.ToLower(strings.TrimSpace(string(p)))) {
	case PlatformWeb, PlatformMacOS, PlatformWindows, PlatformLinux, PlatformIOS, PlatformAndroid, PlatformCLI:
		return Platform(strings.ToLower(strings.TrimSpace(string(p))))
	case PlatformOther:
		return PlatformOther
	default:
		return PlatformOther
	}
}

func hashIdentifier(wsID, projID, raw string) string {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(wsID + "|" + projID + "|" + clean))
	return hex.EncodeToString(sum[:16])
}

func sanitizePath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Strip query strings and fragments so tokens or user IDs in URLs are never persisted.
	if idx := strings.IndexAny(s, "?#"); idx >= 0 {
		s = s[:idx]
	}
	return trimRunes(s, maxPathLen)
}

func trimRunes(raw string, limit int) string {
	clean := strings.TrimSpace(strings.ReplaceAll(raw, "\x00", ""))
	if !utf8.ValidString(clean) {
		clean = strings.ToValidUTF8(clean, "")
	}
	if utf8.RuneCountInString(clean) > limit {
		return string([]rune(clean)[:limit])
	}
	return clean
}

func scrubProps(in map[string]any) map[string]any {
	out := make(map[string]any)
	for k, v := range in {
		if len(out) >= maxPropEntries {
			break
		}
		key := strings.TrimSpace(k)
		if key == "" || len(key) > 48 {
			continue
		}
		lower := strings.ToLower(key)
		sensitive := false
		for _, frag := range sensitiveKeys {
			if strings.Contains(lower, frag) {
				sensitive = true
				break
			}
		}
		if sensitive {
			out[key] = "[REDACTED]"
			continue
		}
		switch val := v.(type) {
		case string:
			out[key] = trimRunes(val, maxPropValueRunes)
		case bool, float64, int, int64:
			out[key] = val
		}
	}
	return out
}

func normalizeOrigins(in []string) ([]string, error) {
	if len(in) > maxAllowedOrigins {
		return nil, apperr.InvalidArgument("TOO_MANY_ORIGINS", "At most 16 allowed origins may be configured.")
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		u, err := url.Parse(trimmed)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, apperr.InvalidArgument("INVALID_ORIGIN", "Allowed origins must be valid http:// or https:// origins.")
		}
		canon := strings.ToLower(u.Scheme + "://" + u.Host)
		if _, dup := seen[canon]; !dup {
			seen[canon] = struct{}{}
			out = append(out, canon)
		}
	}
	return out, nil
}

func originAllowed(reqOrigin string, allowlist []string) bool {
	trimmed := strings.TrimSpace(reqOrigin)
	if trimmed == "" {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	canon := strings.ToLower(u.Scheme + "://" + u.Host)
	for _, allowed := range allowlist {
		if strings.EqualFold(canon, allowed) {
			return true
		}
	}
	return false
}

func fillDailySeries(points []DailyPoint, now time.Time, days int) []DailyPoint {
	byDay := make(map[string]DailyPoint, len(points))
	for _, p := range points {
		byDay[p.Day] = p
	}
	out := make([]DailyPoint, 0, days)
	start := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -(days - 1))
	for i := range days {
		dayKey := start.AddDate(0, 0, i).Format("2006-01-02")
		if existing, ok := byDay[dayKey]; ok {
			out = append(out, existing)
		} else {
			out = append(out, DailyPoint{Day: dayKey})
		}
	}
	return out
}

func nonNilBreakdowns(in []BreakdownItem) []BreakdownItem {
	if in == nil {
		return []BreakdownItem{}
	}
	return in
}
