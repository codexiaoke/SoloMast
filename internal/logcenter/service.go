package logcenter

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

const (
	defaultDailyLimit    = 100000
	minDailyLimit        = 100
	maxDailyLimit        = 5000000
	defaultRetentionDays = 30
	minRetentionDays     = 1
	maxRetentionDays     = 365
	maxBatchEntries      = 100
	defaultQueryLimit    = 50
	maxQueryLimit        = 200
	maxFutureSkew        = 15 * time.Minute
	maxPastAge           = 30 * 24 * time.Hour
)

// Service coordinates structured log ingestion, redaction, and querying.
type Service struct {
	store  Store
	access AccessChecker
	clock  clock.Clock
}

// New constructs a logcenter Service with explicit dependencies.
func New(store Store, access AccessChecker, clk clock.Clock) (*Service, error) {
	if store == nil {
		return nil, errors.New("logcenter store is required")
	}
	if access == nil {
		return nil, errors.New("logcenter access checker is required")
	}
	if clk == nil {
		clk = clock.Real()
	}
	return &Service{store: store, access: access, clock: clk}, nil
}

// ListSources lists configured log ingest sources across a workspace.
func (s *Service) ListSources(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) ([]Source, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	return s.store.ListSources(ctx, workspaceID)
}

// GetOrCreateSource fetches or provisions a project's structured log source.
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
		return SourceWithKey{}, fmt.Errorf("get log source: %w", err)
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return SourceWithKey{}, err
	}
	rawKey, keyHash, keyPrefix, err := generateIngestKey()
	if err != nil {
		return SourceWithKey{}, fmt.Errorf("generate log key: %w", err)
	}
	created, err := s.store.UpsertSource(ctx, Source{
		ID:              id.NewLogSource(),
		WorkspaceID:     workspaceID,
		ProjectID:       projectID,
		Enabled:         true,
		IngestKeyPrefix: keyPrefix,
		DailyLimit:      defaultDailyLimit,
		RetentionDays:   defaultRetentionDays,
	}, keyHash)
	if err != nil {
		return SourceWithKey{}, fmt.Errorf("create log source: %w", err)
	}
	created.ProjectName = proj.Name
	created.ProjectSlug = proj.Slug
	return SourceWithKey{Source: created, IngestKey: rawKey}, nil
}

// UpdateSource updates log source retention and quota policy.
func (s *Service) UpdateSource(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID, in UpdateSourceInput) (Source, error) {
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return Source{}, err
	}
	if in.DailyLimit != nil && (*in.DailyLimit < minDailyLimit || *in.DailyLimit > maxDailyLimit) {
		return Source{}, apperr.InvalidArgument("INVALID_DAILY_LIMIT", "Daily limit must be between 100 and 5,000,000.")
	}
	if in.RetentionDays != nil && (*in.RetentionDays < minRetentionDays || *in.RetentionDays > maxRetentionDays) {
		return Source{}, apperr.InvalidArgument("INVALID_RETENTION", "Retention days must be between 1 and 365.")
	}
	if _, err := s.GetOrCreateSource(ctx, actorID, workspaceID, projectID); err != nil {
		return Source{}, err
	}
	updated, err := s.store.UpdateSourceConfig(ctx, workspaceID, projectID, in)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Source{}, apperr.NotFound("SOURCE_NOT_FOUND", "Log source not found.")
		}
		return Source{}, fmt.Errorf("update log source: %w", err)
	}
	return updated, nil
}

// RotateSourceKey replaces a project's log ingest key immediately.
func (s *Service) RotateSourceKey(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) (SourceWithKey, error) {
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return SourceWithKey{}, err
	}
	if _, err := s.GetOrCreateSource(ctx, actorID, workspaceID, projectID); err != nil {
		return SourceWithKey{}, err
	}
	rawKey, keyHash, keyPrefix, err := generateIngestKey()
	if err != nil {
		return SourceWithKey{}, fmt.Errorf("generate log key: %w", err)
	}
	updated, err := s.store.RotateSourceKey(ctx, workspaceID, projectID, keyHash, keyPrefix)
	if err != nil {
		return SourceWithKey{}, fmt.Errorf("rotate log key: %w", err)
	}
	return SourceWithKey{Source: updated, IngestKey: rawKey}, nil
}

// IngestBatch authenticates X-SoloMast-Log-Key, scrubs secrets from messages and attributes,
// enforces the daily quota, and writes accepted log entries in one transaction.
func (s *Service) IngestBatch(ctx context.Context, rawKey string, entries []IngestEntryInput) (IngestBatchResult, error) {
	trimmedKey := strings.TrimSpace(rawKey)
	if trimmedKey == "" || !strings.HasPrefix(trimmedKey, "sm_log_") {
		return IngestBatchResult{}, apperr.Unauthenticated("INVALID_LOG_KEY", "Invalid log ingest key.")
	}
	if len(entries) == 0 || len(entries) > maxBatchEntries {
		return IngestBatchResult{}, apperr.InvalidArgument("INVALID_BATCH_SIZE", "Batch must contain between 1 and 100 log entries.")
	}
	src, err := s.store.GetSourceByKeyHash(ctx, crypto.HashToken(trimmedKey))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return IngestBatchResult{}, apperr.Unauthenticated("INVALID_LOG_KEY", "Invalid log ingest key.")
		}
		return IngestBatchResult{}, fmt.Errorf("lookup log source: %w", err)
	}
	if !src.Enabled {
		return IngestBatchResult{Accepted: 0, Dropped: len(entries)}, nil
	}

	remaining := max(int(src.DailyLimit-src.EventsToday), 0)
	now := s.clock.Now().UTC()
	records := make([]EntryRecord, 0, min(len(entries), remaining))
	dropped := 0
	redactedCount := 0

	for _, in := range entries {
		if len(records) >= remaining {
			dropped++
			continue
		}
		msg, msgRedacted := scrubMessage(in.Message, maxMessageRunes)
		if msg == "" {
			dropped++
			continue
		}
		attrs, attrRedacted := scrubAttrs(in.Attrs)
		attrsJSON, merr := json.Marshal(attrs)
		if merr != nil {
			attrsJSON = []byte("{}")
		}
		wasRedacted := msgRedacted || attrRedacted
		if wasRedacted {
			redactedCount++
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
		records = append(records, EntryRecord{
			ID:             id.NewLogEntry(),
			WorkspaceID:    src.WorkspaceID,
			ProjectID:      src.ProjectID,
			SourceID:       src.ID,
			Environment:    normalizeShort(in.Environment, "production", 48),
			Service:        normalizeShort(in.Service, "app", 64),
			Level:          normalizeLevel(in.Level),
			Message:        msg,
			TraceID:        normalizeShort(in.TraceID, "", 128),
			ReleaseVersion: normalizeShort(in.ReleaseVersion, "", 64),
			AttrsJSON:      attrsJSON,
			Redacted:       wasRedacted,
			OccurredAt:     occurredAt,
		})
	}

	if err := s.store.InsertBatch(ctx, src.ID, records, int32(dropped)); err != nil { //nolint:gosec // G115: dropped <= maxBatchEntries (100)
		return IngestBatchResult{}, fmt.Errorf("insert log batch: %w", err)
	}
	return IngestBatchResult{
		Accepted: len(records),
		Dropped:  dropped,
		Redacted: redactedCount,
	}, nil
}

// QueryLogs searches redacted structured logs with multi-dimensional filtering.
func (s *Service) QueryLogs(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, filter QueryFilter) (QueryResult, error) {
	if workspaceID.IsZero() {
		return QueryResult{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return QueryResult{}, err
	}
	if filter.Limit <= 0 {
		filter.Limit = defaultQueryLimit
	}
	if filter.Limit > maxQueryLimit {
		filter.Limit = maxQueryLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	filter.Level = strings.ToLower(strings.TrimSpace(filter.Level))
	if filter.Level != "" && filter.Level != "all" {
		filter.Level = string(normalizeLevel(Level(filter.Level)))
	} else {
		filter.Level = ""
	}
	filter.Environment = strings.TrimSpace(filter.Environment)
	filter.Service = strings.TrimSpace(filter.Service)
	filter.TraceID = strings.TrimSpace(filter.TraceID)
	filter.Query = strings.TrimSpace(filter.Query)
	return s.store.QueryLogs(ctx, workspaceID, filter)
}

func generateIngestKey() (raw, hash, prefix string, err error) {
	buf := make([]byte, 24)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", err
	}
	raw = "sm_log_" + hex.EncodeToString(buf)
	hash = crypto.HashToken(raw)
	prefix = raw[:15] + "..."
	return raw, hash, prefix, nil
}

func normalizeLevel(l Level) Level {
	switch Level(strings.ToLower(strings.TrimSpace(string(l)))) {
	case LevelDebug:
		return LevelDebug
	case LevelInfo:
		return LevelInfo
	case LevelWarn:
		return LevelWarn
	case LevelError:
		return LevelError
	case LevelFatal:
		return LevelFatal
	default:
		return LevelInfo
	}
}

func normalizeShort(raw, fallback string, maxRunes int) string {
	clean := strings.TrimSpace(strings.ReplaceAll(raw, "\x00", ""))
	if !utf8.ValidString(clean) {
		clean = strings.ToValidUTF8(clean, "")
	}
	if clean == "" {
		return fallback
	}
	if utf8.RuneCountInString(clean) > maxRunes {
		return string([]rune(clean)[:maxRunes])
	}
	return clean
}
