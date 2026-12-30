package pgstore_test

import (
	"testing"
	"time"

	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/system"
	"solomast/internal/system/pgstore"
)

func TestPGStoreTimelineFilteringAndIsolation(t *testing.T) {
	t.Parallel()

	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()

	wsA := id.NewWorkspace()
	wsB := id.NewWorkspace()
	if _, err := pool.Exec(ctx,
		`INSERT INTO access.workspaces (id, slug, name, kind) VALUES ($1, 'tl-a', 'TL A', 'personal'), ($2, 'tl-b', 'TL B', 'team')`,
		wsA.String(), wsB.String(),
	); err != nil {
		t.Fatalf("insert workspaces: %v", err)
	}

	store := pgstore.New(pool)
	prjA1 := id.NewProject()
	prjA2 := id.NewProject()
	op1 := id.NewOperation()
	baseTime := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)

	seed := []system.TimelineEvent{
		{
			ID:           id.NewEvent(),
			WorkspaceID:  wsA,
			OperationID:  op1,
			EventType:    "idea.converted",
			ProjectID:    prjA1,
			ResourceType: "idea",
			ResourceID:   id.NewIdea().String(),
			Summary:      "Converted idea 1",
			OccurredAt:   baseTime,
			ReceivedAt:   baseTime,
		},
		{
			ID:           id.NewEvent(),
			WorkspaceID:  wsA,
			OperationID:  id.NewOperation(),
			EventType:    "project.stage_changed",
			ProjectID:    prjA2,
			ResourceType: "project",
			ResourceID:   prjA2.String(),
			Summary:      "Moved project 2",
			OccurredAt:   baseTime.Add(2 * time.Hour),
			ReceivedAt:   baseTime.Add(2 * time.Hour),
		},
		{
			ID:           id.NewEvent(),
			WorkspaceID:  wsB,
			OperationID:  op1,
			EventType:    "idea.converted",
			ProjectID:    prjA1,
			ResourceType: "idea",
			ResourceID:   id.NewIdea().String(),
			Summary:      "Foreign workspace event",
			OccurredAt:   baseTime.Add(time.Hour),
			ReceivedAt:   baseTime.Add(time.Hour),
		},
	}
	for _, ev := range seed {
		if _, err := store.InsertTimelineEvent(ctx, ev); err != nil {
			t.Fatalf("InsertTimelineEvent: %v", err)
		}
	}

	// Workspace A query must never return workspace B rows.
	items, total, err := store.ListTimelineEvents(ctx, system.ListTimelineFilter{
		WorkspaceID: wsA,
		Limit:       20,
	})
	if err != nil {
		t.Fatalf("ListTimelineEvents wsA: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("wsA timeline got (%d, total=%d), want (2, 2)", len(items), total)
	}
	// Ordered newest first.
	if items[0].EventType != "project.stage_changed" {
		t.Fatalf("expected newest event first, got %q", items[0].EventType)
	}

	// Filter by projectId + operationId + eventType + time window.
	from := baseTime.Add(-time.Minute)
	to := baseTime.Add(time.Minute)
	filtered, fTotal, err := store.ListTimelineEvents(ctx, system.ListTimelineFilter{
		WorkspaceID: wsA,
		ProjectID:   prjA1,
		OperationID: op1,
		EventType:   "idea.converted",
		From:        &from,
		To:          &to,
		Limit:       10,
	})
	if err != nil {
		t.Fatalf("ListTimelineEvents filtered: %v", err)
	}
	if fTotal != 1 || len(filtered) != 1 || filtered[0].Summary != "Converted idea 1" {
		t.Fatalf("unexpected filtered timeline: total=%d items=%+v", fTotal, filtered)
	}
}
