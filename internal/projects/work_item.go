package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

const (
	maxWorkItemDescLen = 5000
	calendarDateLayout = "2006-01-02"
)

// ListWorkItems lists project tasks, personal tasks, or quick inbox captures visible to actorID.
func (s *Service) ListWorkItems(ctx context.Context, actorID id.UserID, filter ListWorkItemsFilter) (WorkItemPage, error) {
	if filter.WorkspaceID.IsZero() {
		return WorkItemPage{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, filter.WorkspaceID); err != nil {
		return WorkItemPage{}, err
	}
	if filter.Status != nil && !isValidWorkItemStatus(*filter.Status) {
		return WorkItemPage{}, apperr.InvalidArgument("INVALID_WORK_ITEM_STATUS", "Unsupported work item status.")
	}
	if filter.Priority != nil && !isValidWorkItemPriority(*filter.Priority) {
		return WorkItemPage{}, apperr.InvalidArgument("INVALID_WORK_ITEM_PRIORITY", "Unsupported work item priority.")
	}
	if filter.Scope != nil && !isValidWorkItemScope(*filter.Scope) {
		return WorkItemPage{}, apperr.InvalidArgument("INVALID_WORK_ITEM_SCOPE", "Unsupported work item scope.")
	}

	filter.ActorID = actorID
	filter.Limit, filter.Offset = normalizePagination(filter.Limit, filter.Offset)
	filter.Query = trimOptString(filter.Query)

	items, total, err := s.store.ListWorkItems(ctx, filter)
	if err != nil {
		return WorkItemPage{}, fmt.Errorf("list work items: %w", err)
	}
	return WorkItemPage{Items: items, Total: total}, nil
}

// GetWorkItem returns a single work item visible to actorID inside workspaceID.
func (s *Service) GetWorkItem(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, workItemID id.WorkItemID) (WorkItem, error) {
	if workspaceID.IsZero() || workItemID.IsZero() {
		return WorkItem{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and work item ID are required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return WorkItem{}, err
	}
	item, err := s.store.GetWorkItem(ctx, workspaceID, workItemID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return WorkItem{}, apperr.NotFound("WORK_ITEM_NOT_FOUND", "Work item not found in this workspace.")
		}
		return WorkItem{}, fmt.Errorf("get work item: %w", err)
	}
	if item.PersonalOnly && item.CreatedBy != actorID {
		return WorkItem{}, apperr.NotFound("WORK_ITEM_NOT_FOUND", "Work item not found in this workspace.")
	}
	return item, nil
}

// CreateWorkItem creates a project task, personal task, or quick inbox entry.
func (s *Service) CreateWorkItem(ctx context.Context, in CreateWorkItemInput) (WorkItem, error) {
	if in.WorkspaceID.IsZero() {
		return WorkItem{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return WorkItem{}, err
	}

	title := strings.TrimSpace(in.Title)
	if title == "" || len(title) > maxTitleLen {
		return WorkItem{}, apperr.InvalidArgument("INVALID_WORK_ITEM_TITLE", "Work item title must be 1-200 characters.")
	}
	desc := strings.TrimSpace(in.Description)
	if len(desc) > maxWorkItemDescLen {
		return WorkItem{}, apperr.InvalidArgument("INVALID_WORK_ITEM_DESCRIPTION", "Description exceeds maximum length.")
	}
	status := in.Status
	if status == "" {
		status = WorkItemStatusTodo
	}
	if !isValidWorkItemStatus(status) {
		return WorkItem{}, apperr.InvalidArgument("INVALID_WORK_ITEM_STATUS", "Unsupported work item status.")
	}
	priority := in.Priority
	if priority == "" {
		priority = WorkItemPriorityMedium
	}
	if !isValidWorkItemPriority(priority) {
		return WorkItem{}, apperr.InvalidArgument("INVALID_WORK_ITEM_PRIORITY", "Unsupported work item priority.")
	}
	dueDate, err := normalizeCalendarDate(in.DueDate)
	if err != nil {
		return WorkItem{}, apperr.InvalidArgument("INVALID_DUE_DATE", "Due date must use YYYY-MM-DD format.")
	}
	plannedDate, err := normalizeCalendarDate(in.PlannedDate)
	if err != nil {
		return WorkItem{}, apperr.InvalidArgument("INVALID_PLANNED_DATE", "Planned date must use YYYY-MM-DD format.")
	}
	tags, err := normalizeTags(in.Tags)
	if err != nil {
		return WorkItem{}, err
	}

	personalOnly := in.PersonalOnly || status == WorkItemStatusInbox
	if !in.ProjectID.IsZero() {
		personalOnly = false
	}

	now := s.clock.Now().UTC()
	var completedAt *time.Time
	if status == WorkItemStatusDone {
		completedAt = &now
	}

	itemID := id.NewWorkItem()
	opID := id.NewOperation()
	var created WorkItem

	err = s.store.InTx(ctx, func(tx Tx) error {
		if !in.ProjectID.IsZero() {
			if _, getErr := tx.GetProject(ctx, in.WorkspaceID, in.ProjectID); getErr != nil {
				if errors.Is(getErr, ErrNotFound) {
					return apperr.NotFound("PROJECT_NOT_FOUND", "Target project not found in this workspace.")
				}
				return fmt.Errorf("verify project for work item: %w", getErr)
			}
		}

		var txErr error
		item := WorkItem{
			ID:           itemID,
			WorkspaceID:  in.WorkspaceID,
			ProjectID:    in.ProjectID,
			Title:        title,
			Description:  desc,
			Status:       status,
			Priority:     priority,
			AssigneeID:   in.ActorID,
			DueDate:      dueDate,
			PlannedDate:  plannedDate,
			PersonalOnly: personalOnly,
			Tags:         tags,
			CreatedBy:    in.ActorID,
			CompletedAt:  completedAt,
		}
		if err := applyAgentPatch(ctx, tx, &item, in.Agent); err != nil {
			return err
		}
		created, txErr = tx.CreateWorkItem(ctx, item)
		if txErr != nil {
			return fmt.Errorf("create work item: %w", txErr)
		}

		if !created.PersonalOnly {
			metadata := map[string]any{"status": string(created.Status), "priority": string(created.Priority)}
			if in.Agent != nil {
				metadata["agentId"] = in.Agent.AgentID.String()
			}
			if txErr = tx.RecordTimeline(ctx, TimelineRecord{
				ID:           id.NewEvent(),
				WorkspaceID:  in.WorkspaceID,
				OperationID:  opID,
				EventType:    "work_item.created",
				ActorID:      in.ActorID,
				ProjectID:    created.ProjectID,
				ResourceType: "work_item",
				ResourceID:   created.ID.String(),
				Summary:      fmt.Sprintf("Created task %q", created.Title),
				Metadata:     metadata,
				OccurredAt:   now,
			}); txErr != nil {
				return fmt.Errorf("record work item timeline: %w", txErr)
			}
		}

		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			OperationID: opID,
			ActorID:     in.ActorID,
			Action:      "work_item.create",
			TargetType:  "work_item",
			TargetID:    created.ID.String(),
			Result:      "success",
			IPAddr:      in.IPAddr,
			Details:     agentAudit(in.Agent),
		}); txErr != nil {
			return fmt.Errorf("record work item audit: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return WorkItem{}, err
	}
	return created, nil
}

// UpdateWorkItem updates a work item's status, priority, project binding, or personal schedule.
func (s *Service) UpdateWorkItem(ctx context.Context, in UpdateWorkItemInput) (WorkItem, error) {
	if in.WorkspaceID.IsZero() || in.WorkItemID.IsZero() {
		return WorkItem{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and work item ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return WorkItem{}, err
	}

	now := s.clock.Now().UTC()
	opID := id.NewOperation()
	var updated WorkItem

	err := s.store.InTx(ctx, func(tx Tx) error {
		current, txErr := tx.GetWorkItem(ctx, in.WorkspaceID, in.WorkItemID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("WORK_ITEM_NOT_FOUND", "Work item not found in this workspace.")
			}
			return fmt.Errorf("load work item: %w", txErr)
		}
		// Private inbox/personal items are invisible and immutable to other workspace members.
		if current.PersonalOnly && current.CreatedBy != in.ActorID {
			return apperr.NotFound("WORK_ITEM_NOT_FOUND", "Work item not found in this workspace.")
		}
		if txErr = s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); txErr != nil {
			return txErr
		}

		// Check the project again under the row lock in case it moved after gateway authorization.
		if in.Agent != nil && (current.ProjectID != in.Agent.ProjectID || current.PersonalOnly || in.ClearProject || in.ProjectID != nil) {
			return apperr.Forbidden("PROJECT_WRITE_DENIED", "The task is outside the authorized project.")
		}
		next := current
		if in.Title != nil {
			title := strings.TrimSpace(*in.Title)
			if title == "" || len(title) > maxTitleLen {
				return apperr.InvalidArgument("INVALID_WORK_ITEM_TITLE", "Work item title must be 1-200 characters.")
			}
			next.Title = title
		}
		if in.Description != nil {
			desc := strings.TrimSpace(*in.Description)
			if len(desc) > maxWorkItemDescLen {
				return apperr.InvalidArgument("INVALID_WORK_ITEM_DESCRIPTION", "Description exceeds maximum length.")
			}
			next.Description = desc
		}
		if in.ClearProject {
			next.ProjectID = ""
		} else if in.ProjectID != nil && !in.ProjectID.IsZero() {
			if _, getErr := tx.GetProject(ctx, in.WorkspaceID, *in.ProjectID); getErr != nil {
				if errors.Is(getErr, ErrNotFound) {
					return apperr.NotFound("PROJECT_NOT_FOUND", "Target project not found in this workspace.")
				}
				return fmt.Errorf("verify project for work item update: %w", getErr)
			}
			next.ProjectID = *in.ProjectID
			next.PersonalOnly = false
		}
		if in.Status != nil {
			if !isValidWorkItemStatus(*in.Status) {
				return apperr.InvalidArgument("INVALID_WORK_ITEM_STATUS", "Unsupported work item status.")
			}
			next.Status = *in.Status
			if next.Status == WorkItemStatusDone && current.Status != WorkItemStatusDone {
				next.CompletedAt = &now
			} else if next.Status != WorkItemStatusDone {
				next.CompletedAt = nil
			}
		}
		if in.Priority != nil {
			if !isValidWorkItemPriority(*in.Priority) {
				return apperr.InvalidArgument("INVALID_WORK_ITEM_PRIORITY", "Unsupported work item priority.")
			}
			next.Priority = *in.Priority
		}
		if in.ClearDueDate {
			next.DueDate = ""
		} else if in.DueDate != nil {
			parsed, dateErr := normalizeCalendarDate(*in.DueDate)
			if dateErr != nil {
				return apperr.InvalidArgument("INVALID_DUE_DATE", "Due date must use YYYY-MM-DD format.")
			}
			next.DueDate = parsed
		}
		if in.ClearPlannedDate {
			next.PlannedDate = ""
		} else if in.PlannedDate != nil {
			parsed, dateErr := normalizeCalendarDate(*in.PlannedDate)
			if dateErr != nil {
				return apperr.InvalidArgument("INVALID_PLANNED_DATE", "Planned date must use YYYY-MM-DD format.")
			}
			next.PlannedDate = parsed
		}
		if in.PersonalOnly != nil && next.ProjectID.IsZero() {
			next.PersonalOnly = *in.PersonalOnly
		}
		if in.Tags != nil {
			tags, tagErr := normalizeTags(*in.Tags)
			if tagErr != nil {
				return tagErr
			}
			next.Tags = tags
		}

		if current.ProjectID != next.ProjectID && !current.ProjectID.IsZero() {
			if err := tx.DetachWorkItemChildren(ctx, in.WorkspaceID, current.ProjectID, current.ID); err != nil {
				return fmt.Errorf("detach children on project change: %w", err)
			}
			next.ParentID, next.Details = "", nil
		}
		if err := applyAgentPatch(ctx, tx, &next, in.Agent); err != nil {
			return err
		}
		updated, txErr = tx.UpdateWorkItem(ctx, next)
		if txErr != nil {
			return fmt.Errorf("update work item: %w", txErr)
		}

		if !updated.PersonalOnly && (current.Status != updated.Status || in.Agent != nil) {
			eventType, summary := "work_item.updated", fmt.Sprintf("Updated task %q", updated.Title)
			metadata := map[string]any{"fromStatus": string(current.Status), "toStatus": string(updated.Status)}
			if current.Status != updated.Status {
				eventType, summary = "work_item.status_changed", fmt.Sprintf("Task %q marked as %s", updated.Title, updated.Status)
			}
			if in.Agent != nil {
				metadata["agentId"] = in.Agent.AgentID.String()
			}
			if txErr = tx.RecordTimeline(ctx, TimelineRecord{
				ID:           id.NewEvent(),
				WorkspaceID:  in.WorkspaceID,
				OperationID:  opID,
				EventType:    eventType,
				ActorID:      in.ActorID,
				ProjectID:    updated.ProjectID,
				ResourceType: "work_item",
				ResourceID:   updated.ID.String(),
				Summary:      summary,
				Metadata:     metadata,
				OccurredAt:   now,
			}); txErr != nil {
				return fmt.Errorf("record work item update timeline: %w", txErr)
			}
		}

		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			OperationID: opID,
			ActorID:     in.ActorID,
			Action:      "work_item.update",
			TargetType:  "work_item",
			TargetID:    updated.ID.String(),
			Result:      "success",
			IPAddr:      in.IPAddr,
			Details:     agentAudit(in.Agent),
		}); txErr != nil {
			return fmt.Errorf("record work item update audit: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return WorkItem{}, err
	}
	return updated, nil
}

// DeleteWorkItem deletes a work item visible to the caller inside workspaceID.
func (s *Service) DeleteWorkItem(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, workItemID id.WorkItemID, ipAddr string) error {
	if workspaceID.IsZero() || workItemID.IsZero() {
		return apperr.InvalidArgument("INVALID_ID", "Workspace ID and work item ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return err
	}

	opID := id.NewOperation()
	return s.store.InTx(ctx, func(tx Tx) error {
		current, txErr := tx.GetWorkItem(ctx, workspaceID, workItemID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("WORK_ITEM_NOT_FOUND", "Work item not found in this workspace.")
			}
			return fmt.Errorf("load work item for delete: %w", txErr)
		}
		if current.PersonalOnly && current.CreatedBy != actorID {
			return apperr.NotFound("WORK_ITEM_NOT_FOUND", "Work item not found in this workspace.")
		}
		if txErr = s.access.CanWriteWorkspace(ctx, actorID, workspaceID); txErr != nil {
			return txErr
		}

		rows, txErr := tx.DeleteWorkItem(ctx, workspaceID, workItemID)
		if txErr != nil {
			return fmt.Errorf("delete work item: %w", txErr)
		}
		if rows == 0 {
			return apperr.NotFound("WORK_ITEM_NOT_FOUND", "Work item not found in this workspace.")
		}

		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: workspaceID,
			OperationID: opID,
			ActorID:     actorID,
			Action:      "work_item.delete",
			TargetType:  "work_item",
			TargetID:    workItemID.String(),
			Result:      "success",
			IPAddr:      ipAddr,
		}); txErr != nil {
			return fmt.Errorf("record work item delete audit: %w", txErr)
		}
		return nil
	})
}

func isValidWorkItemStatus(v WorkItemStatus) bool {
	switch v {
	case WorkItemStatusInbox, WorkItemStatusTodo, WorkItemStatusDoing, WorkItemStatusReview, WorkItemStatusDone, WorkItemStatusCanceled:
		return true
	default:
		return false
	}
}

func isValidWorkItemPriority(v WorkItemPriority) bool {
	switch v {
	case WorkItemPriorityLow, WorkItemPriorityMedium, WorkItemPriorityHigh, WorkItemPriorityUrgent:
		return true
	default:
		return false
	}
}

func isValidWorkItemScope(v WorkItemScope) bool {
	switch v {
	case WorkItemScopeMy, WorkItemScopeInbox, WorkItemScopeAll:
		return true
	default:
		return false
	}
}

func normalizeCalendarDate(raw string) (string, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "", nil
	}
	parsed, err := time.Parse(calendarDateLayout, cleaned)
	if err != nil {
		return "", err
	}
	return parsed.Format(calendarDateLayout), nil
}
