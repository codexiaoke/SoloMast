package system

import (
	"context"
	"fmt"
	"strings"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/platform/redact"
)

const (
	defaultTimelineLimit = 50
	maxTimelineLimit     = 100
	maxTimelineOffset    = 1_000_000
)

// RecordEvent persists a redacted timeline event for a workspace.
func (s *Service) RecordEvent(ctx context.Context, ev TimelineEvent) (TimelineEvent, error) {
	if ev.WorkspaceID.IsZero() {
		return TimelineEvent{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if strings.TrimSpace(ev.EventType) == "" || strings.TrimSpace(ev.ResourceType) == "" || strings.TrimSpace(ev.ResourceID) == "" {
		return TimelineEvent{}, apperr.InvalidArgument("INVALID_TIMELINE_EVENT", "Event type, resource type, and resource ID are required.")
	}

	now := s.clock.Now().UTC()
	if ev.ID.IsZero() {
		ev.ID = id.NewEvent()
	}
	if ev.OccurredAt.IsZero() {
		ev.OccurredAt = now
	}
	if ev.ReceivedAt.IsZero() {
		ev.ReceivedAt = now
	}
	ev.Metadata = sanitizeMetadata(ev.Metadata)

	created, err := s.store.InsertTimelineEvent(ctx, ev)
	if err != nil {
		return TimelineEvent{}, fmt.Errorf("insert timeline event: %w", err)
	}
	return created, nil
}

// ListTimeline returns paginated timeline events after verifying the caller's
// current workspace read permission.
func (s *Service) ListTimeline(ctx context.Context, actorID id.UserID, filter ListTimelineFilter) (TimelinePage, error) {
	if filter.WorkspaceID.IsZero() {
		return TimelinePage{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	// Verify current membership on every query so revoked members immediately lose timeline visibility.
	if err := s.access.CanReadWorkspace(ctx, actorID, filter.WorkspaceID); err != nil {
		return TimelinePage{}, err
	}

	if filter.From != nil && filter.To != nil && filter.From.After(*filter.To) {
		return TimelinePage{}, apperr.InvalidArgument("INVALID_TIME_RANGE", "Parameter 'from' must not be after 'to'.")
	}
	filter.EventType = strings.TrimSpace(filter.EventType)
	if filter.Limit <= 0 {
		filter.Limit = defaultTimelineLimit
	}
	if filter.Limit > maxTimelineLimit {
		filter.Limit = maxTimelineLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	if filter.Offset > maxTimelineOffset {
		filter.Offset = maxTimelineOffset
	}

	items, total, err := s.store.ListTimelineEvents(ctx, filter)
	if err != nil {
		return TimelinePage{}, fmt.Errorf("list timeline events: %w", err)
	}
	return TimelinePage{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	}, nil
}

func sanitizeMetadata(in map[string]any) map[string]any {
	if len(in) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if redact.IsSensitiveKey(k) {
			out[k] = "[REDACTED]"
			continue
		}
		if nested, ok := v.(map[string]any); ok {
			out[k] = sanitizeMetadata(nested)
			continue
		}
		out[k] = v
	}
	return out
}
