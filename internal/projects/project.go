package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// ListProjects lists and filters projects within a workspace after verifying read access.
func (s *Service) ListProjects(ctx context.Context, actorID id.UserID, filter ListProjectsFilter) (ProjectPage, error) {
	if filter.WorkspaceID.IsZero() {
		return ProjectPage{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, filter.WorkspaceID); err != nil {
		return ProjectPage{}, err
	}
	if filter.Stage != nil && !isValidProjectStage(*filter.Stage) {
		return ProjectPage{}, apperr.InvalidArgument("INVALID_PROJECT_STAGE", "Unsupported project stage filter.")
	}

	filter.Limit, filter.Offset = normalizePagination(filter.Limit, filter.Offset)
	filter.Query = trimOptString(filter.Query)

	if s.projectAccess != nil {
		allFilter := filter
		allFilter.Limit = 1000
		allFilter.Offset = 0
		allItems, _, err := s.store.ListProjects(ctx, allFilter)
		if err != nil {
			return ProjectPage{}, fmt.Errorf("list projects: %w", err)
		}
		visible := make([]Project, 0, len(allItems))
		for _, item := range allItems {
			ok, vErr := s.projectAccess.CanViewProject(ctx, actorID, filter.WorkspaceID, item.ID, string(item.Visibility), item.CreatedBy)
			if vErr != nil {
				return ProjectPage{}, fmt.Errorf("check project visibility: %w", vErr)
			}
			if ok {
				visible = append(visible, item)
			}
		}
		total := int64(len(visible))
		start := min(filter.Offset, len(visible))
		end := min(start+filter.Limit, len(visible))
		return ProjectPage{
			Items:  visible[start:end],
			Total:  total,
			Limit:  filter.Limit,
			Offset: filter.Offset,
		}, nil
	}

	items, total, err := s.store.ListProjects(ctx, filter)
	if err != nil {
		return ProjectPage{}, fmt.Errorf("list projects: %w", err)
	}
	return ProjectPage{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	}, nil
}

// CreateProject directly registers a managed project without going through the idea pool.
func (s *Service) CreateProject(ctx context.Context, in CreateProjectInput) (Project, error) {
	if in.WorkspaceID.IsZero() {
		return Project{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Project{}, err
	}

	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > maxProjectNameLen {
		return Project{}, apperr.InvalidArgument("INVALID_PROJECT_NAME", "Project name must be 1-120 characters.")
	}
	summary := strings.TrimSpace(in.Summary)
	if len(summary) > maxSummaryLen {
		return Project{}, apperr.InvalidArgument("INVALID_PROJECT_SUMMARY", "Project summary exceeds maximum length.")
	}
	repoURL := strings.TrimSpace(in.RepoURL)
	if len(repoURL) > maxRepoURLLen {
		return Project{}, apperr.InvalidArgument("INVALID_REPO_URL", "Repository URL must be at most 512 characters.")
	}

	stage := in.Stage
	if stage == "" {
		stage = StageDiscovery
	}
	if !isValidProjectStage(stage) {
		return Project{}, apperr.InvalidArgument("INVALID_PROJECT_STAGE", "Unsupported project stage.")
	}

	visibility := in.Visibility
	if visibility == "" {
		visibility = VisibilityPrivate
	}
	if !isValidProjectVisibility(visibility) {
		return Project{}, apperr.InvalidArgument("INVALID_PROJECT_VISIBILITY", "Unsupported project visibility.")
	}

	projectID := id.NewProject()
	slug, explicitSlug, err := resolveSlug(in.Slug, name, projectID)
	if err != nil {
		return Project{}, err
	}

	now := s.clock.Now().UTC()
	opID := id.NewOperation()
	var created Project

	err = s.store.InTx(ctx, func(tx Tx) error {
		projectInput := Project{
			ID:          projectID,
			WorkspaceID: in.WorkspaceID,
			Name:        name,
			Slug:        slug,
			Summary:     summary,
			Stage:       stage,
			Visibility:  visibility,
			RepoURL:     repoURL,
			Metadata:    cloneMetadata(in.Metadata),
			CreatedBy:   in.ActorID,
		}

		var txErr error
		created, txErr = tx.CreateProject(ctx, projectInput)
		if txErr != nil {
			if errors.Is(txErr, ErrSlugConflict) && !explicitSlug {
				projectInput.Slug = appendSlugSuffix(slug, projectID)
				created, txErr = tx.CreateProject(ctx, projectInput)
			}
			if txErr != nil {
				if errors.Is(txErr, ErrSlugConflict) {
					return apperr.Conflict("PROJECT_SLUG_CONFLICT", "A project with this slug already exists in the workspace.")
				}
				return fmt.Errorf("create project: %w", txErr)
			}
		}

		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  in.WorkspaceID,
			OperationID:  opID,
			EventType:    "project.created",
			ActorID:      in.ActorID,
			ProjectID:    created.ID,
			ResourceType: "project",
			ResourceID:   created.ID.String(),
			Summary:      fmt.Sprintf("Created project %q", created.Name),
			Metadata: map[string]any{
				"slug":  created.Slug,
				"stage": string(created.Stage),
			},
			OccurredAt: now,
		}); txErr != nil {
			return fmt.Errorf("record project creation timeline: %w", txErr)
		}

		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			OperationID: opID,
			ActorID:     in.ActorID,
			Action:      "project.create",
			TargetType:  "project",
			TargetID:    created.ID.String(),
			Result:      "success",
			IPAddr:      in.IPAddr,
			Details: map[string]any{
				"slug":  created.Slug,
				"stage": string(created.Stage),
			},
		}); txErr != nil {
			return fmt.Errorf("record project creation audit: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return Project{}, err
	}
	return created, nil
}

// GetProject returns a single project strictly scoped to workspaceID after verifying read access.
func (s *Service) GetProject(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) (Project, error) {
	if workspaceID.IsZero() || projectID.IsZero() {
		return Project{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and project ID are required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return Project{}, err
	}

	project, err := s.store.GetProject(ctx, workspaceID, projectID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Project{}, apperr.NotFound("PROJECT_NOT_FOUND", "Project not found in this workspace.")
		}
		return Project{}, fmt.Errorf("get project: %w", err)
	}
	if s.projectAccess != nil {
		ok, vErr := s.projectAccess.CanViewProject(ctx, actorID, workspaceID, project.ID, string(project.Visibility), project.CreatedBy)
		if vErr != nil {
			return Project{}, fmt.Errorf("check project visibility: %w", vErr)
		}
		if !ok {
			return Project{}, apperr.NotFound("PROJECT_NOT_FOUND", "Project not found in this workspace.")
		}
	}
	return project, nil
}

// UpdateProject updates a project's mutable fields and records stage transitions in the timeline.
func (s *Service) UpdateProject(ctx context.Context, in UpdateProjectInput) (Project, error) {
	if in.WorkspaceID.IsZero() || in.ProjectID.IsZero() {
		return Project{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and project ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Project{}, err
	}

	now := s.clock.Now().UTC()
	opID := id.NewOperation()
	var updated Project

	err := s.store.InTx(ctx, func(tx Tx) error {
		current, txErr := tx.GetProject(ctx, in.WorkspaceID, in.ProjectID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("PROJECT_NOT_FOUND", "Project not found in this workspace.")
			}
			return fmt.Errorf("load project for update: %w", txErr)
		}
		if s.projectAccess != nil {
			ok, vErr := s.projectAccess.CanViewProject(ctx, in.ActorID, in.WorkspaceID, current.ID, string(current.Visibility), current.CreatedBy)
			if vErr != nil {
				return fmt.Errorf("check project visibility for update: %w", vErr)
			}
			if !ok {
				return apperr.NotFound("PROJECT_NOT_FOUND", "Project not found in this workspace.")
			}
		}

		next := current
		if in.Name != nil {
			name := strings.TrimSpace(*in.Name)
			if name == "" || len(name) > maxProjectNameLen {
				return apperr.InvalidArgument("INVALID_PROJECT_NAME", "Project name must be 1-120 characters.")
			}
			next.Name = name
		}
		if in.Slug != nil {
			slug := strings.ToLower(strings.TrimSpace(*in.Slug))
			if len(slug) == 0 || len(slug) > maxSlugLen || !slugPattern.MatchString(slug) {
				return apperr.InvalidArgument("INVALID_PROJECT_SLUG", "Project slug must be 1-80 lowercase alphanumeric characters separated by hyphens.")
			}
			next.Slug = slug
		}
		if in.Summary != nil {
			summary := strings.TrimSpace(*in.Summary)
			if len(summary) > maxSummaryLen {
				return apperr.InvalidArgument("INVALID_PROJECT_SUMMARY", "Project summary exceeds maximum length.")
			}
			next.Summary = summary
		}
		if in.Stage != nil {
			if !isValidProjectStage(*in.Stage) {
				return apperr.InvalidArgument("INVALID_PROJECT_STAGE", "Unsupported project stage.")
			}
			next.Stage = *in.Stage
		}
		if in.Visibility != nil {
			if !isValidProjectVisibility(*in.Visibility) {
				return apperr.InvalidArgument("INVALID_PROJECT_VISIBILITY", "Unsupported project visibility.")
			}
			next.Visibility = *in.Visibility
		}
		if in.RepoURL != nil {
			repoURL := strings.TrimSpace(*in.RepoURL)
			if len(repoURL) > maxRepoURLLen {
				return apperr.InvalidArgument("INVALID_REPO_URL", "Repository URL must be at most 512 characters.")
			}
			next.RepoURL = repoURL
		}
		if in.Metadata != nil {
			next.Metadata = cloneMetadata(*in.Metadata)
		}

		updated, txErr = tx.UpdateProject(ctx, next)
		if txErr != nil {
			if errors.Is(txErr, ErrSlugConflict) {
				return apperr.Conflict("PROJECT_SLUG_CONFLICT", "A project with this slug already exists in the workspace.")
			}
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("PROJECT_NOT_FOUND", "Project not found in this workspace.")
			}
			return fmt.Errorf("update project: %w", txErr)
		}

		eventType := "project.updated"
		summaryText := fmt.Sprintf("Updated project %q", updated.Name)
		meta := map[string]any{}
		if current.Stage != updated.Stage {
			eventType = "project.stage_changed"
			summaryText = fmt.Sprintf("Moved project %q from %s to %s", updated.Name, current.Stage, updated.Stage)
			meta["fromStage"] = string(current.Stage)
			meta["toStage"] = string(updated.Stage)
		}

		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  in.WorkspaceID,
			OperationID:  opID,
			EventType:    eventType,
			ActorID:      in.ActorID,
			ProjectID:    updated.ID,
			ResourceType: "project",
			ResourceID:   updated.ID.String(),
			Summary:      summaryText,
			Metadata:     meta,
			OccurredAt:   now,
		}); txErr != nil {
			return fmt.Errorf("record project update timeline: %w", txErr)
		}

		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			OperationID: opID,
			ActorID:     in.ActorID,
			Action:      "project.update",
			TargetType:  "project",
			TargetID:    updated.ID.String(),
			Result:      "success",
			IPAddr:      in.IPAddr,
			Details:     meta,
		}); txErr != nil {
			return fmt.Errorf("record project update audit: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return Project{}, err
	}
	return updated, nil
}

// ListProjectMemories returns workspace-scoped project memory records (origin idea,
// carried-over research reports, and future decisions) after verifying read access.
func (s *Service) ListProjectMemories(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]ProjectMemory, error) {
	if workspaceID.IsZero() || projectID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_ID", "Workspace ID and project ID are required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	if _, err := s.store.GetProject(ctx, workspaceID, projectID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("PROJECT_NOT_FOUND", "Project not found in this workspace.")
		}
		return nil, fmt.Errorf("verify project for memories: %w", err)
	}
	items, err := s.store.ListProjectMemories(ctx, workspaceID, projectID)
	if err != nil {
		return nil, fmt.Errorf("list project memories: %w", err)
	}
	return items, nil
}

// CreateProjectMemory appends a handover note, architecture decision, or note
// to project memory and records a corresponding timeline and audit entry atomically.
func (s *Service) CreateProjectMemory(ctx context.Context, in CreateProjectMemoryInput) (ProjectMemory, error) {
	if in.WorkspaceID.IsZero() || in.ProjectID.IsZero() {
		return ProjectMemory{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and project ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return ProjectMemory{}, err
	}

	if in.Kind != MemoryKindDecision && in.Kind != MemoryKindHandoff && in.Kind != MemoryKindNote {
		return ProjectMemory{}, apperr.InvalidArgument("INVALID_MEMORY_KIND", "Memory kind must be decision, handoff, or note.")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || len(title) > maxTitleLen {
		return ProjectMemory{}, apperr.InvalidArgument("INVALID_MEMORY_TITLE", "Memory title must be 1-200 characters.")
	}
	content := strings.TrimSpace(in.Content)
	if content == "" || len(content) > 12_000 {
		return ProjectMemory{}, apperr.InvalidArgument("INVALID_MEMORY_CONTENT", "Memory content must be 1-12000 characters.")
	}

	confirmed := true
	if in.Confirmed != nil {
		confirmed = *in.Confirmed
	}

	// Only an originating record is a deduplication key. An author can write many memories.
	sourceType := "manual"
	metadata := cloneMetadata(in.Metadata)
	if !in.AgentID.IsZero() {
		sourceType = "agent"
		metadata["agentId"] = in.AgentID.String()
		// Reporting a decision must not confer the developer's independent confirmation.
		confirmed = false
	}
	if !in.AgentReportID.IsZero() {
		sourceType = "agent_report"
		metadata["reportId"] = in.AgentReportID.String()
	}

	now := s.clock.Now().UTC()
	opID := id.NewOperation()
	var created ProjectMemory

	err := s.store.InTx(ctx, func(tx Tx) error {
		prj, txErr := tx.GetProject(ctx, in.WorkspaceID, in.ProjectID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("PROJECT_NOT_FOUND", "Project not found in this workspace.")
			}
			return fmt.Errorf("verify project for memory create: %w", txErr)
		}

		created, txErr = tx.InsertProjectMemory(ctx, ProjectMemory{
			ID:          id.NewMemory(),
			WorkspaceID: in.WorkspaceID,
			ProjectID:   prj.ID,
			Kind:        in.Kind,
			Title:       title,
			Content:     content,
			SourceType:  sourceType,
			SourceID:    in.AgentReportID.String(),
			Confirmed:   confirmed,
			Metadata:    metadata,
			CreatedBy:   in.ActorID,
		})
		if txErr != nil {
			return fmt.Errorf("insert project memory: %w", txErr)
		}

		if txErr = tx.RecordTimeline(ctx, TimelineRecord{
			ID:           id.NewEvent(),
			WorkspaceID:  in.WorkspaceID,
			OperationID:  opID,
			EventType:    "project.memory_added",
			ActorID:      in.ActorID,
			ProjectID:    prj.ID,
			ResourceType: "project_memory",
			ResourceID:   created.ID.String(),
			Summary:      fmt.Sprintf("Added %s memory %q to %q", created.Kind, created.Title, prj.Name),
			Metadata: map[string]any{
				"kind":      string(created.Kind),
				"confirmed": created.Confirmed,
			},
			OccurredAt: now,
		}); txErr != nil {
			return fmt.Errorf("record project memory timeline: %w", txErr)
		}

		if txErr = tx.RecordAudit(ctx, AuditRecord{
			ID:          id.NewAudit(),
			WorkspaceID: in.WorkspaceID,
			OperationID: opID,
			ActorID:     in.ActorID,
			Action:      "project.memory_create",
			TargetType:  "project_memory",
			TargetID:    created.ID.String(),
			Result:      "success",
			IPAddr:      in.IPAddr,
			Details: map[string]any{
				"projectId": prj.ID.String(),
				"kind":      string(created.Kind),
				"agentId":   in.AgentID.String(),
			},
		}); txErr != nil {
			return fmt.Errorf("record project memory audit: %w", txErr)
		}
		return nil
	})
	if err != nil {
		return ProjectMemory{}, err
	}
	return created, nil
}
