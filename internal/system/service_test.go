package system_test

import (
	"context"
	"testing"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/id"
	"solomast/internal/system"
)

type fakeAccess struct {
	allowed map[string]bool
}

func (f *fakeAccess) CanReadWorkspace(_ context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error {
	if f.allowed[workspaceID.String()+":"+actorID.String()] {
		return nil
	}
	return apperr.Forbidden("WORKSPACE_ACCESS_DENIED", "forbidden")
}

type memoryTimelineStore struct {
	events []system.TimelineEvent
}

func (m *memoryTimelineStore) InsertTimelineEvent(_ context.Context, ev system.TimelineEvent) (system.TimelineEvent, error) {
	m.events = append(m.events, ev)
	return ev, nil
}

func (m *memoryTimelineStore) ListTimelineEvents(_ context.Context, filter system.ListTimelineFilter) ([]system.TimelineEvent, int64, error) {
	var matched []system.TimelineEvent
	for _, ev := range m.events {
		if ev.WorkspaceID != filter.WorkspaceID {
			continue
		}
		if !filter.ProjectID.IsZero() && ev.ProjectID != filter.ProjectID {
			continue
		}
		if !filter.OperationID.IsZero() && ev.OperationID != filter.OperationID {
			continue
		}
		if filter.EventType != "" && ev.EventType != filter.EventType {
			continue
		}
		if filter.From != nil && ev.OccurredAt.Before(*filter.From) {
			continue
		}
		if filter.To != nil && ev.OccurredAt.After(*filter.To) {
			continue
		}
		matched = append(matched, ev)
	}
	total := int64(len(matched))
	if filter.Offset >= len(matched) {
		return nil, total, nil
	}
	end := min(filter.Offset+filter.Limit, len(matched))
	return matched[filter.Offset:end], total, nil
}

func TestTimelineAuthorizationIsolationAndRedaction(t *testing.T) {
	t.Parallel()

	wsA := id.NewWorkspace()
	wsB := id.NewWorkspace()
	userA := id.NewUser()
	userB := id.NewUser()

	acc := &fakeAccess{allowed: map[string]bool{
		wsA.String() + ":" + userA.String(): true,
		wsB.String() + ":" + userB.String(): true,
	}}
	store := &memoryTimelineStore{}
	now := time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC)
	svc, err := system.New(store, acc, clock.Fixed{Current: now})
	if err != nil {
		t.Fatalf("system.New: %v", err)
	}

	ctx := t.Context()
	evA, err := svc.RecordEvent(ctx, system.TimelineEvent{
		WorkspaceID:  wsA,
		EventType:    "idea.created",
		ActorID:      userA,
		ResourceType: "idea",
		ResourceID:   id.NewIdea().String(),
		Summary:      "Captured idea",
		Metadata: map[string]any{
			"title":     "test",
			"api_token": "should-never-persist",
		},
	})
	if err != nil {
		t.Fatalf("RecordEvent wsA: %v", err)
	}
	if evA.Metadata["api_token"] != "[REDACTED]" {
		t.Fatalf("expected sensitive metadata key redacted, got %v", evA.Metadata["api_token"])
	}

	if _, err := svc.RecordEvent(ctx, system.TimelineEvent{
		WorkspaceID:  wsB,
		EventType:    "idea.created",
		ActorID:      userB,
		ResourceType: "idea",
		ResourceID:   id.NewIdea().String(),
		Summary:      "Workspace B idea",
	}); err != nil {
		t.Fatalf("RecordEvent wsB: %v", err)
	}

	// User A can read workspace A events only.
	page, err := svc.ListTimeline(ctx, userA, system.ListTimelineFilter{WorkspaceID: wsA})
	if err != nil {
		t.Fatalf("ListTimeline wsA: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].WorkspaceID != wsA {
		t.Fatalf("unexpected wsA timeline page: %+v", page)
	}

	// User A cannot read workspace B timeline.
	_, err = svc.ListTimeline(ctx, userA, system.ListTimelineFilter{WorkspaceID: wsB})
	if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindForbidden {
		t.Fatalf("cross-workspace ListTimeline err = %v, want 403", err)
	}

	// Invalid time window must return 400.
	from := now.Add(time.Hour)
	to := now
	_, err = svc.ListTimeline(ctx, userA, system.ListTimelineFilter{
		WorkspaceID: wsA,
		From:        &from,
		To:          &to,
	})
	if ae, ok := apperr.As(err); !ok || ae.Kind != apperr.KindInvalidArgument {
		t.Fatalf("invalid time range err = %v, want 400", err)
	}
}
