package errtrack

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

const (
	defaultPageLimit     = 30
	maxPageLimit         = 100
	maxPageOffset        = 1_000_000
	defaultDailyLimit    = 5000
	minDailyLimit        = 100
	maxDailyLimit        = 500000
	defaultRetentionDays = 30
	maxIssueEvents       = 25
	maxNotesLen          = 4000
	maxReleaseLen        = 64
	maxCommitLen         = 64
	maxEnvLen            = 48
	maxExcTypeLen        = 120
	maxTitleRunes        = 220
	maxAllowedOrigins    = 16
	alertWindowDuration  = 10 * time.Minute
	maxAlertsPerWindow   = 5
	maxTrackedAlertProjs = 2048
)

type alertThrottle struct {
	mu      sync.Mutex
	buckets map[id.ProjectID][]time.Time
}

func newAlertThrottle() *alertThrottle {
	return &alertThrottle{buckets: make(map[id.ProjectID][]time.Time)}
}

func (t *alertThrottle) allow(projectID id.ProjectID, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	cutoff := now.Add(-alertWindowDuration)
	if len(t.buckets) > maxTrackedAlertProjs {
		for k, times := range t.buckets {
			if len(times) == 0 || times[len(times)-1].Before(cutoff) {
				delete(t.buckets, k)
			}
		}
	}
	entries := t.buckets[projectID]
	kept := entries[:0]
	for _, ts := range entries {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= maxAlertsPerWindow {
		t.buckets[projectID] = kept
		return false
	}
	t.buckets[projectID] = append(kept, now)
	return true
}

// Service coordinates per-project error collection, grouping, triage, and task conversion.
type Service struct {
	store     Store
	access    AccessChecker
	tasks     ProjectTaskCreator
	clock     clock.Clock
	alertHook AlertHook
	alerts    *alertThrottle
}

// New constructs an errtrack Service with explicit dependencies.
func New(store Store, access AccessChecker, tasks ProjectTaskCreator, clk clock.Clock) (*Service, error) {
	if store == nil {
		return nil, errors.New("errtrack store is required")
	}
	if access == nil {
		return nil, errors.New("errtrack access checker is required")
	}
	if clk == nil {
		clk = clock.Real()
	}
	return &Service{
		store:  store,
		access: access,
		tasks:  tasks,
		clock:  clk,
		alerts: newAlertThrottle(),
	}, nil
}

// SetAlertHook registers a best-effort callback invoked when a new or regressed production issue commits.
func (s *Service) SetAlertHook(fn AlertHook) {
	s.alertHook = fn
}

// ListSources lists error tracking sources configured across projects in a workspace.
func (s *Service) ListSources(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) ([]Source, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	items, err := s.store.ListSources(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list error sources: %w", err)
	}
	return items, nil
}

// UpsertSource enables or updates a project's error ingestion configuration.
func (s *Service) UpsertSource(ctx context.Context, in UpsertSourceInput) (UpsertSourceResult, error) {
	if in.WorkspaceID.IsZero() {
		return UpsertSourceResult{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if in.ProjectID.IsZero() {
		return UpsertSourceResult{}, apperr.InvalidArgument("INVALID_PROJECT_ID", "Project ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return UpsertSourceResult{}, err
	}
	daily := in.DailyLimit
	if daily == 0 {
		daily = defaultDailyLimit
	}
	if daily < minDailyLimit || daily > maxDailyLimit {
		return UpsertSourceResult{}, apperr.InvalidArgument("INVALID_DAILY_LIMIT", "Daily limit must be between 100 and 500000.")
	}
	retention := in.RetentionDays
	if retention == 0 {
		retention = defaultRetentionDays
	}
	if retention < 1 || retention > 365 {
		return UpsertSourceResult{}, apperr.InvalidArgument("INVALID_RETENTION_DAYS", "Retention days must be between 1 and 365.")
	}
	sampleRate := in.SampleRate
	if sampleRate == 0 {
		sampleRate = 1.0
	}
	if sampleRate <= 0 || sampleRate > 1.0 {
		return UpsertSourceResult{}, apperr.InvalidArgument("INVALID_SAMPLE_RATE", "Sample rate must be in (0, 1].")
	}
	allowedOrigins, err := normalizeAllowedOrigins(in.AllowedOrigins)
	if err != nil {
		return UpsertSourceResult{}, err
	}

	rawKey, keyHash, keyPrefix, err := generateIngestKey()
	if err != nil {
		return UpsertSourceResult{}, fmt.Errorf("generate error ingest key: %w", err)
	}

	saved, created, err := s.store.UpsertSource(ctx, Source{
		ID:                 id.NewErrorSource(),
		WorkspaceID:        in.WorkspaceID,
		ProjectID:          in.ProjectID,
		Enabled:            in.Enabled,
		IngestKeyPrefix:    keyPrefix,
		DailyLimit:         daily,
		RetentionDays:      retention,
		SampleRate:         sampleRate,
		NotifyOnNew:        in.NotifyOnNew,
		NotifyOnRegression: in.NotifyOnRegression,
		AllowedOrigins:     allowedOrigins,
	}, keyHash, in.ActorID)
	if err != nil {
		if errors.Is(err, ErrProjectNotFound) {
			return UpsertSourceResult{}, apperr.NotFound("PROJECT_NOT_FOUND", "Project not found.")
		}
		return UpsertSourceResult{}, fmt.Errorf("upsert error source: %w", err)
	}
	out := UpsertSourceResult{Source: saved}
	if created {
		out.IngestKey = rawKey
	}
	return out, nil
}

// RotateSourceKey issues a new project ingest key and immediately invalidates the old key.
func (s *Service) RotateSourceKey(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) (UpsertSourceResult, error) {
	if workspaceID.IsZero() {
		return UpsertSourceResult{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if projectID.IsZero() {
		return UpsertSourceResult{}, apperr.InvalidArgument("INVALID_PROJECT_ID", "Project ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return UpsertSourceResult{}, err
	}
	rawKey, keyHash, keyPrefix, err := generateIngestKey()
	if err != nil {
		return UpsertSourceResult{}, fmt.Errorf("generate rotated error ingest key: %w", err)
	}
	saved, err := s.store.RotateSourceKey(ctx, workspaceID, projectID, keyHash, keyPrefix, actorID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return UpsertSourceResult{}, apperr.NotFound("ERROR_SOURCE_NOT_FOUND", "Error tracking source is not enabled for this project.")
		}
		return UpsertSourceResult{}, fmt.Errorf("rotate error ingest key: %w", err)
	}
	return UpsertSourceResult{Source: saved, IngestKey: rawKey}, nil
}

// SendTestEvent records a marked test error event for a configured project without skewing production stats.
func (s *Service) SendTestEvent(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) (IngestResult, error) {
	if workspaceID.IsZero() || projectID.IsZero() {
		return IngestResult{}, apperr.InvalidArgument("INVALID_REQUEST", "Workspace and project IDs are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return IngestResult{}, err
	}
	src, err := s.store.GetSourceByProject(ctx, workspaceID, projectID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return IngestResult{}, apperr.NotFound("ERROR_SOURCE_NOT_FOUND", "Enable error tracking for this project first.")
		}
		return IngestResult{}, fmt.Errorf("load error source for test: %w", err)
	}
	return s.ingestForSource(ctx, src, IngestInput{
		ExceptionType:  "TestError",
		Message:        "SoloMast 应用异常中心连通性测试事件（不会计入正式统计）",
		StackTrace:     "TestError: SoloMast synthetic check\n    at sendTestEvent (solomast/errtrack:1:1)",
		Level:          LevelWarning,
		Platform:       PlatformWeb,
		Environment:    "staging",
		ReleaseVersion: "v0.0.0-test",
		Channel:        "test",
		Tags:           map[string]string{"synthetic": "true"},
		IsTest:         true,
	})
}

// Ingest validates a project ingest key, scrubs PII/secrets, deduplicates, and groups the event.
func (s *Service) Ingest(ctx context.Context, in IngestInput) (IngestResult, error) {
	key := strings.TrimSpace(in.IngestKey)
	if len(key) < 16 || len(key) > 256 {
		return IngestResult{}, apperr.Unauthenticated("INVALID_INGEST_KEY", "Valid X-SoloMast-Error-Key is required.")
	}
	src, err := s.store.GetSourceByKeyHash(ctx, crypto.HashToken(key))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return IngestResult{}, apperr.Unauthenticated("INVALID_INGEST_KEY", "Unknown or revoked error ingest key.")
		}
		return IngestResult{}, fmt.Errorf("lookup error ingest key: %w", err)
	}
	if !src.Enabled {
		return IngestResult{}, apperr.Forbidden("ERROR_SOURCE_DISABLED", "Error collection is disabled for this project.")
	}
	if len(src.AllowedOrigins) > 0 {
		origin, ok := extractNormalizedOrigin(in.RequestOrigin)
		if !ok || !slices.Contains(src.AllowedOrigins, origin) {
			return IngestResult{}, apperr.Forbidden("ORIGIN_NOT_ALLOWED", "Request origin is not permitted for this project error key.")
		}
	}
	// External ingest endpoints must never bypass daily quotas or production stats via client-supplied isTest.
	in.IsTest = false
	return s.ingestForSource(ctx, src, in)
}

func (s *Service) ingestForSource(ctx context.Context, src Source, in IngestInput) (IngestResult, error) {
	excType := scrubText(in.ExceptionType, maxExcTypeLen)
	if excType == "" {
		excType = "Error"
	}
	msg := scrubText(in.Message, maxMessageRunes)
	if msg == "" {
		return IngestResult{}, apperr.InvalidArgument("INVALID_MESSAGE", "Error message is required.")
	}
	stack := scrubStackTrace(in.StackTrace)
	culprit := scrubText(in.Culprit, 160)
	if culprit == "" {
		culprit = extractCulprit(stack)
	}

	level := in.Level
	if level == "" {
		level = LevelError
	}
	if !validLevel(level) {
		return IngestResult{}, apperr.InvalidArgument("INVALID_LEVEL", "Unsupported error level.")
	}
	platform := in.Platform
	if platform == "" {
		platform = PlatformWeb
	}
	if !validPlatform(platform) {
		platform = PlatformOther
	}
	env := scrubText(in.Environment, maxEnvLen)
	if env == "" {
		env = "production"
	}
	rel := scrubText(in.ReleaseVersion, maxReleaseLen)
	channel := scrubText(in.Channel, 32)
	clientEventID := strings.TrimSpace(in.ClientEventID)
	if len(clientEventID) > 128 {
		clientEventID = clientEventID[:128]
	}

	var userHash string
	if rawUID := strings.TrimSpace(in.UserID); rawUID != "" {
		// Scope the anonymous user hash to the project so cross-project correlation is impossible.
		userHash = crypto.HashToken(src.ProjectID.String() + ":" + rawUID)
	}

	now := s.clock.Now().UTC()
	occurred := now
	if in.OccurredAt != nil && !in.OccurredAt.IsZero() {
		occurred = in.OccurredAt.UTC()
	}

	title := excType + ": " + msg
	if utf8.RuneCountInString(title) > maxTitleRunes {
		title = string([]rune(title)[:maxTitleRunes])
	}
	fp := buildFingerprint(src.ProjectID.String(), excType, culprit, msg)
	shortCode, err := generateShortCode(now.Year())
	if err != nil {
		return IngestResult{}, fmt.Errorf("generate error short code: %w", err)
	}

	ev := Event{
		ID:             id.NewErrorEvent(),
		WorkspaceID:    src.WorkspaceID,
		ProjectID:      src.ProjectID,
		ClientEventID:  clientEventID,
		ExceptionType:  excType,
		Message:        msg,
		StackTrace:     stack,
		Level:          level,
		Platform:       platform,
		Environment:    env,
		ReleaseVersion: rel,
		Channel:        channel,
		UserHash:       userHash,
		Tags:           scrubTags(in.Tags),
		Context:        scrubContext(in.Context),
		IsTest:         in.IsTest,
		OccurredAt:     occurred,
		ReceivedAt:     now,
	}
	issueDraft := Issue{
		ID:                 id.NewErrorIssue(),
		WorkspaceID:        src.WorkspaceID,
		ProjectID:          src.ProjectID,
		Fingerprint:        fp,
		ShortCode:          shortCode,
		ExceptionType:      excType,
		Title:              title,
		Culprit:            culprit,
		Level:              level,
		Platform:           platform,
		Environment:        env,
		Status:             StatusOpen,
		IsTest:             in.IsTest,
		AffectedUsersKnown: userHash != "",
		FirstRelease:       rel,
		LastRelease:        rel,
		FirstSeenAt:        occurred,
		LastSeenAt:         occurred,
	}

	res, savedIssue, err := s.store.IngestTx(ctx, src, ev, issueDraft)
	if err != nil {
		if errors.Is(err, ErrQuotaExceeded) {
			return IngestResult{}, &apperr.Error{
				Kind:      apperr.KindTooManyRequests,
				Code:      "DAILY_QUOTA_EXCEEDED",
				Message:   "Project daily error event quota reached; event recorded as dropped.",
				Retryable: false,
			}
		}
		return IngestResult{}, fmt.Errorf("ingest error event: %w", err)
	}

	// Never trigger production alerts for synthetic test events or deduplicated retries,
	// and throttle per project so randomized fingerprint floods cannot bomb external channels.
	if s.alertHook != nil && !in.IsTest && !res.Deduplicated {
		if (res.IsNewIssue && src.NotifyOnNew) || (res.Regressed && src.NotifyOnRegression) {
			if s.alerts == nil || s.alerts.allow(src.ProjectID, now) {
				s.alertHook(ctx, AlertEvent{
					WorkspaceID: src.WorkspaceID,
					ProjectName: src.ProjectName,
					Issue:       savedIssue,
					Regressed:   res.Regressed,
				})
			}
		}
	}
	return res, nil
}

// ListIssues returns paginated error issues and workspace summary stats.
func (s *Service) ListIssues(ctx context.Context, actorID id.UserID, filter ListIssuesFilter) (IssuePage, error) {
	if filter.WorkspaceID.IsZero() {
		return IssuePage{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, filter.WorkspaceID); err != nil {
		return IssuePage{}, err
	}
	if filter.Status != nil && !validStatus(*filter.Status) {
		return IssuePage{}, apperr.InvalidArgument("INVALID_STATUS", "Unsupported issue status.")
	}
	if filter.Level != nil && !validLevel(*filter.Level) {
		return IssuePage{}, apperr.InvalidArgument("INVALID_LEVEL", "Unsupported error level.")
	}
	if filter.Platform != nil && !validPlatform(*filter.Platform) {
		return IssuePage{}, apperr.InvalidArgument("INVALID_PLATFORM", "Unsupported error platform.")
	}
	if filter.Limit <= 0 {
		filter.Limit = defaultPageLimit
	}
	if filter.Limit > maxPageLimit {
		filter.Limit = maxPageLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	if filter.Offset > maxPageOffset {
		filter.Offset = maxPageOffset
	}
	filter.Environment = strings.TrimSpace(filter.Environment)
	filter.Release = strings.TrimSpace(filter.Release)
	filter.Query = strings.TrimSpace(filter.Query)

	items, total, stats, err := s.store.ListIssues(ctx, filter)
	if err != nil {
		return IssuePage{}, fmt.Errorf("list error issues: %w", err)
	}
	return IssuePage{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
		Stats:  stats,
	}, nil
}

// GetIssue returns one error issue alongside its recent sanitized event occurrences.
func (s *Service) GetIssue(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, issueID string) (IssueDetail, error) {
	if workspaceID.IsZero() {
		return IssueDetail{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if !id.ValidErrorIssue(issueID) {
		return IssueDetail{}, issueNotFound()
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return IssueDetail{}, err
	}
	issue, err := s.store.GetIssue(ctx, workspaceID, issueID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return IssueDetail{}, issueNotFound()
		}
		return IssueDetail{}, fmt.Errorf("get error issue: %w", err)
	}
	events, err := s.store.ListIssueEvents(ctx, workspaceID, issueID, maxIssueEvents)
	if err != nil {
		return IssueDetail{}, fmt.Errorf("list error issue events: %w", err)
	}
	return IssueDetail{Issue: issue, Events: events}, nil
}

// UpdateIssue modifies issue triage status, resolved release, linked commit, or internal notes.
func (s *Service) UpdateIssue(ctx context.Context, in UpdateIssueInput) (Issue, error) {
	if in.WorkspaceID.IsZero() {
		return Issue{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if !id.ValidErrorIssue(in.IssueID) {
		return Issue{}, issueNotFound()
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Issue{}, err
	}
	current, err := s.store.GetIssue(ctx, in.WorkspaceID, in.IssueID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Issue{}, issueNotFound()
		}
		return Issue{}, fmt.Errorf("load error issue: %w", err)
	}
	if in.Status != nil {
		if !validStatus(*in.Status) {
			return Issue{}, apperr.InvalidArgument("INVALID_STATUS", "Unsupported issue status.")
		}
		current.Status = *in.Status
	}
	if in.ResolvedRelease != nil {
		rel := strings.TrimSpace(*in.ResolvedRelease)
		if utf8.RuneCountInString(rel) > maxReleaseLen {
			return Issue{}, apperr.InvalidArgument("INVALID_RELEASE", "Resolved release exceeds max length.")
		}
		current.ResolvedRelease = rel
	}
	if in.LinkedCommit != nil {
		commit := strings.TrimSpace(*in.LinkedCommit)
		if utf8.RuneCountInString(commit) > maxCommitLen {
			return Issue{}, apperr.InvalidArgument("INVALID_COMMIT", "Linked commit exceeds max length.")
		}
		current.LinkedCommit = commit
	}
	if in.Notes != nil {
		notes := strings.TrimSpace(*in.Notes)
		if utf8.RuneCountInString(notes) > maxNotesLen {
			return Issue{}, apperr.InvalidArgument("INVALID_NOTES", "Notes exceed max length.")
		}
		current.Notes = notes
	}

	updated, err := s.store.UpdateIssue(ctx, current, in.ActorID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Issue{}, issueNotFound()
		}
		return Issue{}, fmt.Errorf("update error issue: %w", err)
	}
	return updated, nil
}

// ConvertToTask creates a real project work item linked to the error issue.
func (s *Service) ConvertToTask(ctx context.Context, in ConvertTaskInput) (Issue, error) {
	if in.WorkspaceID.IsZero() {
		return Issue{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if !id.ValidErrorIssue(in.IssueID) {
		return Issue{}, issueNotFound()
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Issue{}, err
	}
	if s.tasks == nil {
		return Issue{}, apperr.Unavailable("PROJECTS_UNAVAILABLE", "Project task creation is unavailable.", nil)
	}
	issue, err := s.store.GetIssue(ctx, in.WorkspaceID, in.IssueID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Issue{}, issueNotFound()
		}
		return Issue{}, fmt.Errorf("load error issue for conversion: %w", err)
	}
	if issue.LinkedWorkItemID != nil {
		return issue, nil
	}

	taskTitle := fmt.Sprintf("[异常 %s] %s", issue.ShortCode, issue.Title)
	if utf8.RuneCountInString(taskTitle) > 190 {
		taskTitle = string([]rune(taskTitle)[:190])
	}
	var desc strings.Builder
	fmt.Fprintf(&desc, "异常编号: %s\n异常类型: %s\n平台/环境: %s / %s\n累计发生: %d 次",
		issue.ShortCode, issue.ExceptionType, issue.Platform, issue.Environment, issue.EventCount)
	if issue.Culprit != "" {
		desc.WriteString("\n关键位置: " + issue.Culprit)
	}
	if issue.LastRelease != "" {
		desc.WriteString("\n最近版本: " + issue.LastRelease)
	}

	workItemID, err := s.tasks.CreateProjectTask(ctx, in.WorkspaceID, issue.ProjectID, in.ActorID, taskTitle, desc.String(), in.Priority)
	if err != nil {
		return Issue{}, err
	}
	nextStatus := issue.Status
	if nextStatus == StatusOpen || nextStatus == StatusRegressed {
		nextStatus = StatusInProgress
	}
	updated, err := s.store.LinkWorkItem(ctx, in.WorkspaceID, issue.ID, workItemID, nextStatus, in.ActorID)
	if err != nil {
		return Issue{}, fmt.Errorf("link error work item: %w", err)
	}
	return updated, nil
}

// DeleteIssue removes an error issue and its events inside a workspace.
func (s *Service) DeleteIssue(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, issueID string) error {
	if workspaceID.IsZero() {
		return apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if !id.ValidErrorIssue(issueID) {
		return issueNotFound()
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return err
	}
	if err := s.store.DeleteIssue(ctx, workspaceID, issueID, actorID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return issueNotFound()
		}
		return fmt.Errorf("delete error issue: %w", err)
	}
	return nil
}

// ShouldRegress exposes regression release comparison for store-level transactional updates.
func ShouldRegress(resolvedRelease, eventRelease string) bool {
	return shouldRegress(resolvedRelease, eventRelease)
}

func generateIngestKey() (raw, hash, prefix string, err error) {
	token, err := crypto.RandomToken(24)
	if err != nil {
		return "", "", "", err
	}
	raw = "sm_err_" + token
	hash = crypto.HashToken(raw)
	prefix = raw
	if len(prefix) > 14 {
		prefix = prefix[:14]
	}
	return raw, hash, prefix, nil
}

func generateShortCode(year int) (string, error) {
	var raw [3]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("ERR-%04d-%s", year, strings.ToUpper(hex.EncodeToString(raw[:]))), nil
}

func validLevel(l Level) bool {
	switch l {
	case LevelFatal, LevelError, LevelWarning:
		return true
	default:
		return false
	}
}

func validPlatform(p Platform) bool {
	switch p {
	case PlatformWeb, PlatformBackend, PlatformElectron, PlatformAndroid, PlatformIOS, PlatformGo, PlatformCLI, PlatformUpdater, PlatformOther:
		return true
	default:
		return false
	}
}

func validStatus(st Status) bool {
	switch st {
	case StatusOpen, StatusInProgress, StatusResolved, StatusIgnored, StatusRegressed:
		return true
	default:
		return false
	}
}

func issueNotFound() error {
	return apperr.NotFound("ERROR_ISSUE_NOT_FOUND", "Error issue not found.")
}

func normalizeAllowedOrigins(raw []string) ([]string, error) {
	if len(raw) > maxAllowedOrigins {
		return nil, apperr.InvalidArgument("TOO_MANY_ALLOWED_ORIGINS", "At most 16 allowed origins may be configured.")
	}
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		origin, ok := parseStrictOrigin(trimmed)
		if !ok {
			return nil, apperr.InvalidArgument("INVALID_ALLOWED_ORIGIN", "Allowed origins must be explicit http(s) origins such as https://app.example.com.")
		}
		if !slices.Contains(out, origin) {
			out = append(out, origin)
		}
	}
	return out, nil
}

// extractNormalizedOrigin parses either an Origin header or full Referer URL into scheme://host[:port].
func extractNormalizedOrigin(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "null") {
		return "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u == nil || u.Host == "" || u.User != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", false
	}
	return scheme + "://" + strings.ToLower(u.Host), true
}

func parseStrictOrigin(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || u.Host == "" || u.User != nil {
		return "", false
	}
	if u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", false
	}
	if strings.Contains(u.Host, "*") {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if scheme == "https" {
		return "https://" + strings.ToLower(u.Host), true
	}
	if scheme == "http" && (host == "localhost" || host == "127.0.0.1") {
		return "http://" + strings.ToLower(u.Host), true
	}
	return "", false
}
