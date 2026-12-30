package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// ListIdeas lists and filters ideas within a single workspace after verifying read access.
func (s *Service) ListIdeas(ctx context.Context, actorID id.UserID, filter ListIdeasFilter) (IdeasPage, error) {
	if filter.WorkspaceID.IsZero() {
		return IdeasPage{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, filter.WorkspaceID); err != nil {
		return IdeasPage{}, err
	}
	if filter.Status != nil && !isValidIdeaStatus(*filter.Status) {
		return IdeasPage{}, apperr.InvalidArgument("INVALID_IDEA_STATUS", "Unsupported idea status filter.")
	}

	filter.Limit, filter.Offset = normalizePagination(filter.Limit, filter.Offset)
	filter.Category = trimOptString(filter.Category)
	filter.Tag = trimOptString(filter.Tag)
	filter.Query = trimOptString(filter.Query)

	items, total, err := s.store.ListIdeas(ctx, filter)
	if err != nil {
		return IdeasPage{}, fmt.Errorf("list ideas: %w", err)
	}
	return IdeasPage{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	}, nil
}

// CreateIdea quickly captures a new idea without triggering automatic background research.
func (s *Service) CreateIdea(ctx context.Context, in CreateIdeaInput) (Idea, error) {
	if in.WorkspaceID.IsZero() {
		return Idea{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Idea{}, err
	}

	title := strings.TrimSpace(in.Title)
	if title == "" || len(title) > maxTitleLen {
		return Idea{}, apperr.InvalidArgument("INVALID_IDEA_TITLE", "Idea title must be 1-200 characters.")
	}
	summary := strings.TrimSpace(in.Summary)
	if len(summary) > maxSummaryLen {
		return Idea{}, apperr.InvalidArgument("INVALID_IDEA_SUMMARY", "Idea summary exceeds maximum length.")
	}
	category := strings.TrimSpace(in.Category)
	if len(category) > maxCategoryLen {
		return Idea{}, apperr.InvalidArgument("INVALID_IDEA_CATEGORY", "Idea category must be at most 64 characters.")
	}
	tags, err := normalizeTags(in.Tags)
	if err != nil {
		return Idea{}, err
	}

	now := s.clock.Now().UTC()
	ideaID := id.NewIdea()
	opID := id.NewOperation()
	var created Idea

	err = s.store.InTx(ctx, func(tx Tx) error {
		resolvedCatID, resolvedCatName, catErr := resolveIdeaCategoryTx(
			ctx, tx, in.WorkspaceID, in.ActorID, in.CategoryID, category,
		)
		if catErr != nil {
			return catErr
		}

		var txErr error
		created, txErr = tx.CreateIdea(ctx, Idea{
			ID:          ideaID,
			WorkspaceID: in.WorkspaceID,
			Title:       title,
			Summary:     summary,
			CategoryID:  resolvedCatID,
			Category:    resolvedCatName,
			Tags:        tags,
			Status:      IdeaStatusActive,
			Starred:     in.Starred,
			Pinned:      in.Pinned,
			CreatedBy:   in.ActorID,
		})
		if txErr != nil {
			return fmt.Errorf("create idea: %w", txErr)
		}

		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  in.WorkspaceID,
			OperationID:  opID,
			EventType:    "idea.created",
			ActorID:      in.ActorID,
			ResourceType: "idea",
			ResourceID:   created.ID.String(),
			Summary:      fmt.Sprintf("Captured idea %q", created.Title),
			Metadata: map[string]any{
				"category": created.Category,
				"tags":     created.Tags,
			},
			OccurredAt: now,
		}); txErr != nil {
			return fmt.Errorf("record idea creation timeline: %w", txErr)
		}

		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			OperationID: opID,
			ActorID:     in.ActorID,
			Action:      "idea.create",
			TargetType:  "idea",
			TargetID:    created.ID.String(),
			Result:      "success",
			IPAddr:      in.IPAddr,
		}); txErr != nil {
			return fmt.Errorf("record idea creation audit: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return Idea{}, err
	}
	return created, nil
}

// GetIdea returns a single idea strictly scoped to workspaceID after verifying read access.
func (s *Service) GetIdea(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, ideaID id.IdeaID) (Idea, error) {
	if workspaceID.IsZero() || ideaID.IsZero() {
		return Idea{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and idea ID are required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return Idea{}, err
	}

	idea, err := s.store.GetIdea(ctx, workspaceID, ideaID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Idea{}, apperr.NotFound("IDEA_NOT_FOUND", "Idea not found in this workspace.")
		}
		return Idea{}, fmt.Errorf("get idea: %w", err)
	}
	return idea, nil
}

// UpdateIdea patches an existing idea's fields, flags, or shelved/archived status.
func (s *Service) UpdateIdea(ctx context.Context, in UpdateIdeaInput) (Idea, error) {
	if in.WorkspaceID.IsZero() || in.IdeaID.IsZero() {
		return Idea{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and idea ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Idea{}, err
	}

	now := s.clock.Now().UTC()
	opID := id.NewOperation()
	var updated Idea

	err := s.store.InTx(ctx, func(tx Tx) error {
		current, txErr := tx.LockIdeaForConversion(ctx, in.WorkspaceID, in.IdeaID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("IDEA_NOT_FOUND", "Idea not found in this workspace.")
			}
			return fmt.Errorf("lock idea for update: %w", txErr)
		}

		// Re-check write access after locking so revoked members cannot mutate queued writes.
		if txErr = s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); txErr != nil {
			return txErr
		}

		next := current
		if in.Title != nil {
			title := strings.TrimSpace(*in.Title)
			if title == "" || len(title) > maxTitleLen {
				return apperr.InvalidArgument("INVALID_IDEA_TITLE", "Idea title must be 1-200 characters.")
			}
			next.Title = title
		}
		if in.Summary != nil {
			summary := strings.TrimSpace(*in.Summary)
			if len(summary) > maxSummaryLen {
				return apperr.InvalidArgument("INVALID_IDEA_SUMMARY", "Idea summary exceeds maximum length.")
			}
			next.Summary = summary
		}
		if in.CategoryID != nil || in.Category != nil {
			var targetCatID id.CategoryID
			var targetCatName string
			if in.CategoryID != nil {
				targetCatID = *in.CategoryID
			}
			if in.Category != nil {
				targetCatName = *in.Category
			}
			resolvedCatID, resolvedCatName, catErr := resolveIdeaCategoryTx(
				ctx, tx, in.WorkspaceID, in.ActorID, targetCatID, targetCatName,
			)
			if catErr != nil {
				return catErr
			}
			next.CategoryID = resolvedCatID
			next.Category = resolvedCatName
		}
		if in.Tags != nil {
			tags, tagErr := normalizeTags(*in.Tags)
			if tagErr != nil {
				return tagErr
			}
			next.Tags = tags
		}
		if in.Status != nil {
			if !isMutableIdeaStatus(*in.Status) {
				return apperr.InvalidArgument("INVALID_IDEA_STATUS", "Status must be active, shelved, or archived.")
			}
			if current.Status == IdeaStatusConverted {
				return apperr.Conflict("IDEA_ALREADY_CONVERTED", "Converted ideas cannot have their status manually changed.")
			}
			next.Status = *in.Status
		}
		if in.Starred != nil {
			next.Starred = *in.Starred
		}
		if in.Pinned != nil {
			next.Pinned = *in.Pinned
		}

		updated, txErr = tx.UpdateIdea(ctx, next)
		if txErr != nil {
			return fmt.Errorf("update idea: %w", txErr)
		}

		eventType := "idea.updated"
		summaryText := fmt.Sprintf("Updated idea %q", updated.Title)
		meta := map[string]any{}
		if current.Status != updated.Status {
			eventType = "idea.status_changed"
			summaryText = fmt.Sprintf("Changed idea %q status from %s to %s", updated.Title, current.Status, updated.Status)
			meta["fromStatus"] = string(current.Status)
			meta["toStatus"] = string(updated.Status)
		}

		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  in.WorkspaceID,
			OperationID:  opID,
			EventType:    eventType,
			ActorID:      in.ActorID,
			ProjectID:    updated.ProjectID,
			ResourceType: "idea",
			ResourceID:   updated.ID.String(),
			Summary:      summaryText,
			Metadata:     meta,
			OccurredAt:   now,
		}); txErr != nil {
			return fmt.Errorf("record idea update timeline: %w", txErr)
		}

		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			OperationID: opID,
			ActorID:     in.ActorID,
			Action:      "idea.update",
			TargetType:  "idea",
			TargetID:    updated.ID.String(),
			Result:      "success",
			IPAddr:      in.IPAddr,
			Details:     meta,
		}); txErr != nil {
			return fmt.Errorf("record idea update audit: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return Idea{}, err
	}
	return updated, nil
}

// ConvertIdea idempotently converts an idea into a managed project inside a short
// row-locked transaction. Concurrent conversions for the same idea serialize on
// SELECT ... FOR UPDATE so at most one project is created.
func (s *Service) ConvertIdea(ctx context.Context, in ConvertIdeaInput) (ConvertIdeaResult, error) {
	if in.WorkspaceID.IsZero() || in.IdeaID.IsZero() {
		return ConvertIdeaResult{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and idea ID are required.")
	}
	// Reject non-members before touching any workspace rows so outsiders cannot probe idea IDs.
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return ConvertIdeaResult{}, err
	}

	stage := in.Stage
	if stage == "" {
		stage = StageDiscovery
	}
	if !isValidProjectStage(stage) {
		return ConvertIdeaResult{}, apperr.InvalidArgument("INVALID_PROJECT_STAGE", "Unsupported project stage.")
	}

	visibility := in.Visibility
	if visibility == "" {
		visibility = VisibilityPrivate
	}
	if !isValidProjectVisibility(visibility) {
		return ConvertIdeaResult{}, apperr.InvalidArgument("INVALID_PROJECT_VISIBILITY", "Unsupported project visibility.")
	}

	now := s.clock.Now().UTC()
	var result ConvertIdeaResult

	err := s.store.InTx(ctx, func(tx Tx) error {
		// Lock the idea row first to serialize concurrent conversions in the same workspace.
		idea, txErr := tx.LockIdeaForConversion(ctx, in.WorkspaceID, in.IdeaID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("IDEA_NOT_FOUND", "Idea not found in this workspace.")
			}
			return fmt.Errorf("lock idea for conversion: %w", txErr)
		}

		// Re-verify access after acquiring the lock and BEFORE reusing an existing project,
		// so revoked members cannot probe project IDs by retrying an old idea conversion.
		if txErr = s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); txErr != nil {
			return txErr
		}

		if !idea.ProjectID.IsZero() {
			existing, getErr := tx.GetProject(ctx, in.WorkspaceID, idea.ProjectID)
			if getErr != nil {
				return fmt.Errorf("load existing converted project: %w", getErr)
			}
			result = ConvertIdeaResult{
				ProjectID: existing.ID,
				Created:   false,
				Project:   existing,
			}
			return nil
		}

		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = idea.Title
		}
		if len(name) > maxProjectNameLen {
			name = strings.TrimSpace(name[:maxProjectNameLen])
		}
		summary := strings.TrimSpace(in.Summary)
		if summary == "" {
			summary = idea.Summary
		}
		if len(summary) > maxSummaryLen {
			return apperr.InvalidArgument("INVALID_PROJECT_SUMMARY", "Project summary exceeds maximum length.")
		}

		projectID := id.NewProject()
		slug, explicitSlug, slugErr := resolveSlug(in.Slug, name, projectID)
		if slugErr != nil {
			return slugErr
		}

		projectInput := Project{
			ID:           projectID,
			WorkspaceID:  in.WorkspaceID,
			Name:         name,
			Slug:         slug,
			Summary:      summary,
			Stage:        stage,
			Visibility:   visibility,
			Metadata:     map[string]any{},
			SourceIdeaID: idea.ID,
			CreatedBy:    in.ActorID,
		}

		created, createErr := tx.CreateProject(ctx, projectInput)
		if createErr != nil {
			if errors.Is(createErr, ErrSlugConflict) && !explicitSlug {
				// Auto-derived slug collided with an existing project; disambiguate with ID suffix.
				projectInput.Slug = appendSlugSuffix(slug, projectID)
				created, createErr = tx.CreateProject(ctx, projectInput)
			}
			if createErr != nil {
				if errors.Is(createErr, ErrSlugConflict) {
					return apperr.Conflict("PROJECT_SLUG_CONFLICT", "A project with this slug already exists in the workspace.")
				}
				return fmt.Errorf("create project from idea: %w", createErr)
			}
		}

		if _, txErr = tx.LinkIdeaToProject(ctx, in.WorkspaceID, idea.ID, created.ID); txErr != nil {
			return fmt.Errorf("link idea to project: %w", txErr)
		}

		// Record the originating idea as confirmed project memory.
		originContent := idea.Title
		if idea.Summary != "" {
			originContent = idea.Title + "\n\n" + idea.Summary
		}
		if _, txErr = tx.InsertProjectMemory(ctx, ProjectMemory{
			ID:          id.NewMemory(),
			WorkspaceID: in.WorkspaceID,
			ProjectID:   created.ID,
			Kind:        MemoryKindIdeaOrigin,
			Title:       "Originating Idea: " + idea.Title,
			Content:     originContent,
			SourceType:  "idea",
			SourceID:    idea.ID.String(),
			Confirmed:   true,
			Metadata: map[string]any{
				"category": idea.Category,
				"tags":     idea.Tags,
			},
			CreatedBy: in.ActorID,
		}); txErr != nil {
			return fmt.Errorf("record idea origin memory: %w", txErr)
		}

		// Carry over all prior research reports as unconfirmed reference material per PRD 3.1.
		reports, carryErr := tx.LoadIdeaResearchCarryOvers(ctx, in.WorkspaceID, idea.ID)
		if carryErr != nil {
			return fmt.Errorf("load idea research reports for carry-over: %w", carryErr)
		}
		for _, rpt := range reports {
			if _, memErr := tx.InsertProjectMemory(ctx, ProjectMemory{
				ID:          id.NewMemory(),
				WorkspaceID: in.WorkspaceID,
				ProjectID:   created.ID,
				Kind:        MemoryKindResearchReport,
				Title:       "Research Report: " + rpt.Topic,
				Content:     rpt.MarkdownBody,
				SourceType:  "research_report",
				SourceID:    rpt.ReportID,
				Confirmed:   false,
				Metadata: map[string]any{
					"summary":     rpt.Summary,
					"stopReason":  rpt.StopReason,
					"sourceCount": rpt.SourceCount,
				},
				CreatedBy: in.ActorID,
			}); memErr != nil {
				return fmt.Errorf("carry over research report %s: %w", rpt.ReportID, memErr)
			}
		}

		opID := id.NewOperation()
		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  in.WorkspaceID,
			OperationID:  opID,
			EventType:    "idea.converted",
			ActorID:      in.ActorID,
			ProjectID:    created.ID,
			ResourceType: "idea",
			ResourceID:   idea.ID.String(),
			Summary:      fmt.Sprintf("Converted idea %q into project %q", idea.Title, created.Name),
			Metadata: map[string]any{
				"ideaId":      idea.ID.String(),
				"projectId":   created.ID.String(),
				"projectSlug": created.Slug,
			},
			OccurredAt: now,
		}); txErr != nil {
			return fmt.Errorf("record idea conversion timeline: %w", txErr)
		}

		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			OperationID: opID,
			ActorID:     in.ActorID,
			Action:      "idea.convert",
			TargetType:  "project",
			TargetID:    created.ID.String(),
			Result:      "success",
			IPAddr:      in.IPAddr,
			Details: map[string]any{
				"ideaId":      idea.ID.String(),
				"projectSlug": created.Slug,
			},
		}); txErr != nil {
			return fmt.Errorf("record idea conversion audit: %w", txErr)
		}

		result = ConvertIdeaResult{
			ProjectID: created.ID,
			Created:   true,
			Project:   created,
		}
		return nil
	})
	if err != nil {
		return ConvertIdeaResult{}, err
	}
	return result, nil
}

func trimOptString(v *string) *string {
	if v == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*v)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
