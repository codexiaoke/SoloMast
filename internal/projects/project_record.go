package projects

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// ProjectScope binds a request to the authorized project and actor.
type ProjectScope struct {
	WorkspaceID id.WorkspaceID
	ProjectID   id.ProjectID
	ActorID     id.UserID
	AgentID     id.AgentID
	AgentName   string
}

func writeProjectRecord[K ~string](ctx context.Context, s *Service, scope ProjectScope, action string, write func(Tx, Project) (K, int32, error)) error {
	if scope.AgentID.IsZero() || scope.ProjectID.IsZero() || scope.WorkspaceID.IsZero() {
		return apperr.InvalidArgument("INVALID_AGENT", "An authenticated project agent is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, scope.ActorID, scope.WorkspaceID); err != nil {
		return err
	}
	return s.store.InTx(ctx, func(tx Tx) error {
		project, err := tx.GetProject(ctx, scope.WorkspaceID, scope.ProjectID)
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("PROJECT_NOT_FOUND", "Project not found.")
		}
		if err != nil {
			return fmt.Errorf("load project: %w", err)
		}
		kind, _, _ := strings.Cut(action, ".")
		key, version, err := write(tx, project)
		if err != nil {
			return err
		}
		op := id.NewOperation()
		meta := map[string]any{"version": version, "agentId": scope.AgentID.String(), "projectId": scope.ProjectID.String()}
		if err := tx.RecordTimeline(ctx, TimelineRecord{
			ID: id.NewEvent(), WorkspaceID: scope.WorkspaceID, OperationID: op, ActorID: scope.ActorID, ProjectID: scope.ProjectID,
			EventType: action, ResourceType: kind, ResourceID: string(key), Metadata: meta,
			Summary: fmt.Sprintf("%s · %s v%d", scope.AgentName, action, version), OccurredAt: s.clock.Now().UTC(),
		}); err != nil {
			return fmt.Errorf("record project event: %w", err)
		}
		return tx.RecordAudit(ctx, AuditRecord{ID: id.NewAudit(), WorkspaceID: scope.WorkspaceID, OperationID: op,
			ActorID: scope.ActorID, Action: action, TargetType: kind, TargetID: string(key), Result: "success", Details: meta})
	})
}

func linkedProjectTasks(ctx context.Context, tx Tx, scope ProjectScope, links []string) (map[string]WorkItem, error) {
	// The work-item store locks rows in a transaction. Keep the order stable across all Agent writes.
	items := make(map[string]WorkItem, len(links))
	links = slices.Clone(links)
	slices.Sort(links)
	for _, raw := range slices.Compact(links) {
		key, err := id.ParseWorkItem(raw)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_WORK_ITEM_LINK", "Invalid work item ID.")
		}
		task, err := tx.GetWorkItem(ctx, scope.WorkspaceID, key)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("verify linked task: %w", err)
		}
		if err != nil || task.ProjectID != scope.ProjectID || task.PersonalOnly || task.Status == WorkItemStatusInbox {
			return nil, apperr.InvalidArgument("INVALID_WORK_ITEM_LINK", "Only tasks in this project can be linked.")
		}
		items[raw] = task
	}
	return items, nil
}
