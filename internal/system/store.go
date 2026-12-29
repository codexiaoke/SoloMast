// Package system owns panel-wide operational coordination primitives including
// the unified workspace-scoped operation timeline and (in M1-B+) background task tracking.
package system

import (
	"context"
	"time"

	"solomast/internal/platform/id"
)

// TimelineEvent represents a persisted workspace-scoped operation timeline record.
type TimelineEvent struct {
	ID           id.EventID
	WorkspaceID  id.WorkspaceID
	OperationID  id.OperationID
	EventType    string
	ActorID      id.UserID
	ProjectID    id.ProjectID
	ResourceType string
	ResourceID   string
	Summary      string
	Metadata     map[string]any
	OccurredAt   time.Time
	ReceivedAt   time.Time
}

// ListTimelineFilter filters paginated timeline queries inside a single workspace.
type ListTimelineFilter struct {
	WorkspaceID id.WorkspaceID
	ProjectID   id.ProjectID
	OperationID id.OperationID
	EventType   string
	From        *time.Time
	To          *time.Time
	Limit       int
	Offset      int
}

// TimelinePage holds a paginated slice of timeline events and the matching total count.
type TimelinePage struct {
	Items  []TimelineEvent
	Total  int64
	Limit  int
	Offset int
}

// AccessChecker verifies whether the caller can read events in a workspace.
type AccessChecker interface {
	CanReadWorkspace(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) error
}

// Store defines the persistence boundary required by the system domain.
type Store interface {
	InsertTimelineEvent(ctx context.Context, ev TimelineEvent) (TimelineEvent, error)
	ListTimelineEvents(ctx context.Context, filter ListTimelineFilter) ([]TimelineEvent, int64, error)
}
