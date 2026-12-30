package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

const maxCategorySortOrder = 10000

// ListIdeaCategories lists workspace-scoped custom idea categories with live idea counts.
func (s *Service) ListIdeaCategories(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) ([]IdeaCategory, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	items, err := s.store.ListIdeaCategories(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list idea categories: %w", err)
	}
	return items, nil
}

// CreateIdeaCategory creates a new workspace-scoped custom idea category.
func (s *Service) CreateIdeaCategory(ctx context.Context, in CreateIdeaCategoryInput) (IdeaCategory, error) {
	if in.WorkspaceID.IsZero() {
		return IdeaCategory{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return IdeaCategory{}, err
	}

	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > maxCategoryLen {
		return IdeaCategory{}, apperr.InvalidArgument("INVALID_IDEA_CATEGORY", "Category name must be 1-64 characters.")
	}
	if in.SortOrder < 0 || in.SortOrder > maxCategorySortOrder {
		return IdeaCategory{}, apperr.InvalidArgument("INVALID_SORT_ORDER", "Sort order must be between 0 and 10000.")
	}

	now := s.clock.Now().UTC()
	catID := id.NewCategory()
	opID := id.NewOperation()
	var created IdeaCategory

	err := s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		created, txErr = tx.CreateIdeaCategory(ctx, IdeaCategory{
			ID:          catID,
			WorkspaceID: in.WorkspaceID,
			Name:        name,
			SortOrder:   in.SortOrder,
			CreatedBy:   in.ActorID,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrCategoryConflict) {
				return apperr.Conflict("IDEA_CATEGORY_CONFLICT", "An idea category with this name already exists.")
			}
			return fmt.Errorf("create idea category: %w", txErr)
		}

		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  in.WorkspaceID,
			OperationID:  opID,
			EventType:    "idea_category.created",
			ActorID:      in.ActorID,
			ResourceType: "idea_category",
			ResourceID:   created.ID.String(),
			Summary:      fmt.Sprintf("Created idea category %q", created.Name),
			Metadata:     map[string]any{"name": created.Name},
			OccurredAt:   now,
		}); txErr != nil {
			return fmt.Errorf("record category creation timeline: %w", txErr)
		}

		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			OperationID: opID,
			ActorID:     in.ActorID,
			Action:      "idea_category.create",
			TargetType:  "idea_category",
			TargetID:    created.ID.String(),
			Result:      "success",
			IPAddr:      in.IPAddr,
		}); txErr != nil {
			return fmt.Errorf("record category creation audit: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return IdeaCategory{}, err
	}
	return created, nil
}

// UpdateIdeaCategory renames or reorders a category and atomically syncs linked ideas.
func (s *Service) UpdateIdeaCategory(ctx context.Context, in UpdateIdeaCategoryInput) (IdeaCategory, error) {
	if in.WorkspaceID.IsZero() || in.CategoryID.IsZero() {
		return IdeaCategory{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and category ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return IdeaCategory{}, err
	}

	now := s.clock.Now().UTC()
	opID := id.NewOperation()
	var updated IdeaCategory

	err := s.store.InTx(ctx, func(tx Tx) error {
		current, txErr := tx.GetIdeaCategory(ctx, in.WorkspaceID, in.CategoryID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("IDEA_CATEGORY_NOT_FOUND", "Idea category not found in this workspace.")
			}
			return fmt.Errorf("get idea category: %w", txErr)
		}
		// Re-check write access inside transaction before mutating workspace state.
		if txErr = s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); txErr != nil {
			return txErr
		}

		next := current
		if in.Name != nil {
			name := strings.TrimSpace(*in.Name)
			if name == "" || len(name) > maxCategoryLen {
				return apperr.InvalidArgument("INVALID_IDEA_CATEGORY", "Category name must be 1-64 characters.")
			}
			next.Name = name
		}
		if in.SortOrder != nil {
			if *in.SortOrder < 0 || *in.SortOrder > maxCategorySortOrder {
				return apperr.InvalidArgument("INVALID_SORT_ORDER", "Sort order must be between 0 and 10000.")
			}
			next.SortOrder = *in.SortOrder
		}

		updated, txErr = tx.UpdateIdeaCategory(ctx, next)
		if txErr != nil {
			if errors.Is(txErr, ErrCategoryConflict) {
				return apperr.Conflict("IDEA_CATEGORY_CONFLICT", "An idea category with this name already exists.")
			}
			return fmt.Errorf("update idea category: %w", txErr)
		}
		updated.IdeaCount = current.IdeaCount

		if current.Name != updated.Name {
			if txErr = tx.SyncIdeasCategoryName(ctx, in.WorkspaceID, updated.ID, updated.Name); txErr != nil {
				return fmt.Errorf("sync ideas category name: %w", txErr)
			}
		}

		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  in.WorkspaceID,
			OperationID:  opID,
			EventType:    "idea_category.updated",
			ActorID:      in.ActorID,
			ResourceType: "idea_category",
			ResourceID:   updated.ID.String(),
			Summary:      fmt.Sprintf("Updated idea category %q", updated.Name),
			Metadata:     map[string]any{"fromName": current.Name, "toName": updated.Name},
			OccurredAt:   now,
		}); txErr != nil {
			return fmt.Errorf("record category update timeline: %w", txErr)
		}

		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			OperationID: opID,
			ActorID:     in.ActorID,
			Action:      "idea_category.update",
			TargetType:  "idea_category",
			TargetID:    updated.ID.String(),
			Result:      "success",
			IPAddr:      in.IPAddr,
		}); txErr != nil {
			return fmt.Errorf("record category update audit: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return IdeaCategory{}, err
	}
	return updated, nil
}

// DeleteIdeaCategory deletes a category and clears the classification on linked ideas.
func (s *Service) DeleteIdeaCategory(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, categoryID id.CategoryID, ipAddr string) error {
	if workspaceID.IsZero() || categoryID.IsZero() {
		return apperr.InvalidArgument("INVALID_ID", "Workspace ID and category ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return err
	}

	now := s.clock.Now().UTC()
	opID := id.NewOperation()

	return s.store.InTx(ctx, func(tx Tx) error {
		current, txErr := tx.GetIdeaCategory(ctx, workspaceID, categoryID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("IDEA_CATEGORY_NOT_FOUND", "Idea category not found in this workspace.")
			}
			return fmt.Errorf("get idea category for delete: %w", txErr)
		}
		// Re-check write access inside transaction before deleting workspace state.
		if txErr = s.access.CanWriteWorkspace(ctx, actorID, workspaceID); txErr != nil {
			return txErr
		}

		if txErr = tx.ClearIdeasCategory(ctx, workspaceID, categoryID); txErr != nil {
			return fmt.Errorf("clear ideas category: %w", txErr)
		}
		rows, txErr := tx.DeleteIdeaCategory(ctx, workspaceID, categoryID)
		if txErr != nil {
			return fmt.Errorf("delete idea category: %w", txErr)
		}
		if rows == 0 {
			return apperr.NotFound("IDEA_CATEGORY_NOT_FOUND", "Idea category not found in this workspace.")
		}

		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  workspaceID,
			OperationID:  opID,
			EventType:    "idea_category.deleted",
			ActorID:      actorID,
			ResourceType: "idea_category",
			ResourceID:   categoryID.String(),
			Summary:      fmt.Sprintf("Deleted idea category %q", current.Name),
			Metadata:     map[string]any{"name": current.Name},
			OccurredAt:   now,
		}); txErr != nil {
			return fmt.Errorf("record category deletion timeline: %w", txErr)
		}

		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: workspaceID,
			OperationID: opID,
			ActorID:     actorID,
			Action:      "idea_category.delete",
			TargetType:  "idea_category",
			TargetID:    categoryID.String(),
			Result:      "success",
			IPAddr:      ipAddr,
		}); txErr != nil {
			return fmt.Errorf("record category deletion audit: %w", txErr)
		}
		return nil
	})
}

// resolveIdeaCategoryTx binds an idea to a persisted idea_categories row inside the active
// transaction. Passing a categoryID verifies membership; passing a free-form category name
// reuses an existing case-insensitive match or inserts a new workspace category row.
func resolveIdeaCategoryTx(
	ctx context.Context,
	tx Tx,
	workspaceID id.WorkspaceID,
	actorID id.UserID,
	categoryID id.CategoryID,
	categoryName string,
) (id.CategoryID, string, error) {
	if !categoryID.IsZero() {
		cat, err := tx.GetIdeaCategory(ctx, workspaceID, categoryID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return "", "", apperr.NotFound("IDEA_CATEGORY_NOT_FOUND", "Idea category not found in this workspace.")
			}
			return "", "", fmt.Errorf("lookup idea category: %w", err)
		}
		return cat.ID, cat.Name, nil
	}

	name := strings.TrimSpace(categoryName)
	if name == "" {
		return "", "", nil
	}
	if len(name) > maxCategoryLen {
		return "", "", apperr.InvalidArgument("INVALID_IDEA_CATEGORY", "Idea category must be at most 64 characters.")
	}

	existing, err := tx.GetIdeaCategoryByName(ctx, workspaceID, name)
	if err == nil {
		return existing.ID, existing.Name, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return "", "", fmt.Errorf("lookup idea category by name: %w", err)
	}

	created, err := tx.CreateIdeaCategory(ctx, IdeaCategory{
		ID:          id.NewCategory(),
		WorkspaceID: workspaceID,
		Name:        name,
		SortOrder:   0,
		CreatedBy:   actorID,
	})
	if err != nil {
		if errors.Is(err, ErrCategoryConflict) {
			// Concurrent request created the same category name; load the winner cleanly.
			again, retryErr := tx.GetIdeaCategoryByName(ctx, workspaceID, name)
			if retryErr != nil {
				return "", "", fmt.Errorf("reload concurrent idea category: %w", retryErr)
			}
			return again.ID, again.Name, nil
		}
		return "", "", fmt.Errorf("auto-create idea category: %w", err)
	}
	return created.ID, created.Name, nil
}
