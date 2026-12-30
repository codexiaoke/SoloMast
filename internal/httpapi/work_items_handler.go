package httpapi

import (
	"context"

	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/projects"
)

// ListWorkItems returns workspace project tasks, personal tasks, or inbox items visible to the caller.
func (h *apiHandler) ListWorkItems(
	ctx context.Context,
	request generated.ListWorkItemsRequestObject,
) (generated.ListWorkItemsResponseObject, error) {
	svc, err := h.requireProjectsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}

	var prjFilter *id.ProjectID
	if request.Params.ProjectId != nil && *request.Params.ProjectId != "" {
		parsed, parseErr := id.ParseProject(*request.Params.ProjectId)
		if parseErr != nil {
			return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
		}
		prjFilter = &parsed
	}
	var statusFilter *projects.WorkItemStatus
	if request.Params.Status != nil {
		v := projects.WorkItemStatus(*request.Params.Status)
		statusFilter = &v
	}
	var priorityFilter *projects.WorkItemPriority
	if request.Params.Priority != nil {
		v := projects.WorkItemPriority(*request.Params.Priority)
		priorityFilter = &v
	}
	var scopeFilter *projects.WorkItemScope
	if request.Params.Scope != nil {
		v := projects.WorkItemScope(*request.Params.Scope)
		scopeFilter = &v
	}

	page, err := svc.ListWorkItems(ctx, actor.UserID, projects.ListWorkItemsFilter{
		WorkspaceID: wsID,
		ProjectID:   prjFilter,
		Status:      statusFilter,
		Priority:    priorityFilter,
		Scope:       scopeFilter,
		Query:       request.Params.Q,
		Limit:       derefInt(request.Params.Limit),
		Offset:      derefInt(request.Params.Offset),
	})
	if err != nil {
		return nil, err
	}

	items := make([]generated.WorkItem, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, toWorkItemDTO(item))
	}
	return generated.ListWorkItems200JSONResponse{
		Items: items,
		Total: int(page.Total),
	}, nil
}

// CreateWorkItem creates a project task, personal task, or quick inbox capture.
func (h *apiHandler) CreateWorkItem(
	ctx context.Context,
	request generated.CreateWorkItemRequestObject,
) (generated.CreateWorkItemResponseObject, error) {
	svc, err := h.requireProjectsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	var projectID id.ProjectID
	if request.Body.ProjectId != nil && *request.Body.ProjectId != "" {
		parsed, parseErr := id.ParseProject(*request.Body.ProjectId)
		if parseErr != nil {
			return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
		}
		projectID = parsed
	}
	var status projects.WorkItemStatus
	if request.Body.Status != nil {
		status = projects.WorkItemStatus(*request.Body.Status)
	}
	var priority projects.WorkItemPriority
	if request.Body.Priority != nil {
		priority = projects.WorkItemPriority(*request.Body.Priority)
	}
	var tags []string
	if request.Body.Tags != nil {
		tags = *request.Body.Tags
	}

	created, err := svc.CreateWorkItem(ctx, projects.CreateWorkItemInput{
		ActorID:      actor.UserID,
		WorkspaceID:  wsID,
		ProjectID:    projectID,
		Title:        request.Body.Title,
		Description:  derefString(request.Body.Description),
		Status:       status,
		Priority:     priority,
		DueDate:      derefString(request.Body.DueDate),
		PlannedDate:  derefString(request.Body.PlannedDate),
		PersonalOnly: derefBool(request.Body.PersonalOnly),
		Tags:         tags,
		IPAddr:       requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateWorkItem201JSONResponse(toWorkItemDTO(created)), nil
}

// UpdateWorkItem patches a work item's status, schedule, priority, or project binding.
func (h *apiHandler) UpdateWorkItem(
	ctx context.Context,
	request generated.UpdateWorkItemRequestObject,
) (generated.UpdateWorkItemResponseObject, error) {
	svc, err := h.requireProjectsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	workItemID, err := id.ParseWorkItem(request.WorkItemId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORK_ITEM_ID", "Invalid work item identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	var projectID *id.ProjectID
	if request.Body.ProjectId != nil && *request.Body.ProjectId != "" {
		parsed, parseErr := id.ParseProject(*request.Body.ProjectId)
		if parseErr != nil {
			return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
		}
		projectID = &parsed
	}
	var status *projects.WorkItemStatus
	if request.Body.Status != nil {
		v := projects.WorkItemStatus(*request.Body.Status)
		status = &v
	}
	var priority *projects.WorkItemPriority
	if request.Body.Priority != nil {
		v := projects.WorkItemPriority(*request.Body.Priority)
		priority = &v
	}

	updated, err := svc.UpdateWorkItem(ctx, projects.UpdateWorkItemInput{
		ActorID:          actor.UserID,
		WorkspaceID:      wsID,
		WorkItemID:       workItemID,
		Title:            request.Body.Title,
		Description:      request.Body.Description,
		ProjectID:        projectID,
		ClearProject:     derefBool(request.Body.ClearProject),
		Status:           status,
		Priority:         priority,
		DueDate:          request.Body.DueDate,
		ClearDueDate:     derefBool(request.Body.ClearDueDate),
		PlannedDate:      request.Body.PlannedDate,
		ClearPlannedDate: derefBool(request.Body.ClearPlannedDate),
		PersonalOnly:     request.Body.PersonalOnly,
		Tags:             request.Body.Tags,
		IPAddr:           requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateWorkItem200JSONResponse(toWorkItemDTO(updated)), nil
}

// DeleteWorkItem deletes a work item inside workspaceID.
func (h *apiHandler) DeleteWorkItem(
	ctx context.Context,
	request generated.DeleteWorkItemRequestObject,
) (generated.DeleteWorkItemResponseObject, error) {
	svc, err := h.requireProjectsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	workItemID, err := id.ParseWorkItem(request.WorkItemId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORK_ITEM_ID", "Invalid work item identifier.")
	}

	if err := svc.DeleteWorkItem(ctx, actor.UserID, wsID, workItemID, requestMetaFromContext(ctx).IPAddr); err != nil {
		return nil, err
	}
	return generated.DeleteWorkItem204Response{}, nil
}

// ListProjectSources lists repositories, directories, and services bound to a project.
func (h *apiHandler) ListProjectSources(
	ctx context.Context,
	request generated.ListProjectSourcesRequestObject,
) (generated.ListProjectSourcesResponseObject, error) {
	svc, err := h.requireProjectsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	prjID, err := id.ParseProject(request.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
	}

	sources, err := svc.ListProjectSources(ctx, actor.UserID, wsID, prjID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.ProjectSource, 0, len(sources))
	for _, src := range sources {
		items = append(items, toProjectSourceDTO(src))
	}
	return generated.ListProjectSources200JSONResponse{Items: items}, nil
}

// PreviewProjectImport analyzes candidate repositories or directories for duplicate matches.
func (h *apiHandler) PreviewProjectImport(
	ctx context.Context,
	request generated.PreviewProjectImportRequestObject,
) (generated.PreviewProjectImportResponseObject, error) {
	svc, err := h.requireProjectsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	candidates := make([]projects.ImportCandidateInput, 0, len(request.Body.Candidates))
	for _, c := range request.Body.Candidates {
		candidates = append(candidates, projects.ImportCandidateInput{
			Kind:        projects.ProjectSourceKind(c.Kind),
			Name:        derefString(c.Name),
			Locator:     c.Locator,
			Branch:      derefString(c.Branch),
			DeviceLabel: derefString(c.DeviceLabel),
			Summary:     derefString(c.Summary),
		})
	}

	previews, err := svc.PreviewProjectImport(ctx, actor.UserID, wsID, candidates)
	if err != nil {
		return nil, err
	}
	items := make([]generated.ImportCandidatePreview, 0, len(previews))
	for _, p := range previews {
		var dupID, dupName *string
		if !p.DuplicateOfProjectID.IsZero() {
			s := p.DuplicateOfProjectID.String()
			dupID = &s
		}
		if p.DuplicateOfProjectName != "" {
			s := p.DuplicateOfProjectName
			dupName = &s
		}
		items = append(items, generated.ImportCandidatePreview{
			Index:                  p.Index,
			Kind:                   generated.ProjectSourceKind(p.Kind),
			SuggestedName:          p.SuggestedName,
			Locator:                p.Locator,
			NormalizedLocator:      p.NormalizedLocator,
			Branch:                 p.Branch,
			DeviceLabel:            p.DeviceLabel,
			Summary:                p.Summary,
			SuggestedAction:        generated.ImportCandidatePreviewSuggestedAction(p.SuggestedAction),
			DuplicateOfProjectId:   dupID,
			DuplicateOfProjectName: dupName,
			DuplicateReason:        p.DuplicateReason,
		})
	}
	return generated.PreviewProjectImport200JSONResponse{Items: items}, nil
}

// CommitProjectImport executes user-confirmed batch project creations and source merges.
func (h *apiHandler) CommitProjectImport(
	ctx context.Context,
	request generated.CommitProjectImportRequestObject,
) (generated.CommitProjectImportResponseObject, error) {
	svc, err := h.requireProjectsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	items := make([]projects.CommitProjectImportItem, 0, len(request.Body.Items))
	for _, item := range request.Body.Items {
		var targetID id.ProjectID
		if item.TargetProjectId != nil && *item.TargetProjectId != "" {
			parsed, parseErr := id.ParseProject(*item.TargetProjectId)
			if parseErr != nil {
				return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid target project identifier.")
			}
			targetID = parsed
		}
		items = append(items, projects.CommitProjectImportItem{
			Action:          string(item.Action),
			Kind:            projects.ProjectSourceKind(item.Kind),
			Name:            derefString(item.Name),
			Locator:         item.Locator,
			Branch:          derefString(item.Branch),
			DeviceLabel:     derefString(item.DeviceLabel),
			Summary:         derefString(item.Summary),
			TargetProjectID: targetID,
		})
	}

	res, err := svc.CommitProjectImport(ctx, actor.UserID, wsID, items, requestMetaFromContext(ctx).IPAddr)
	if err != nil {
		return nil, err
	}

	dtoResults := make([]generated.CommitProjectImportResult, 0, len(res.Results))
	for _, r := range res.Results {
		var prjID, srcID *string
		if !r.ProjectID.IsZero() {
			s := r.ProjectID.String()
			prjID = &s
		}
		if !r.SourceID.IsZero() {
			s := r.SourceID.String()
			srcID = &s
		}
		dtoResults = append(dtoResults, generated.CommitProjectImportResult{
			Action:      generated.CommitProjectImportResultAction(r.Action),
			ProjectId:   prjID,
			ProjectName: r.ProjectName,
			SourceId:    srcID,
			Locator:     r.Locator,
		})
	}
	return generated.CommitProjectImport200JSONResponse{
		Results:      dtoResults,
		CreatedCount: res.CreatedCount,
		MergedCount:  res.MergedCount,
		SkippedCount: res.SkippedCount,
	}, nil
}

func toWorkItemDTO(item projects.WorkItem) generated.WorkItem {
	tags := item.Tags
	if tags == nil {
		tags = []string{}
	}
	var prjID, assigneeID, dueDate, plannedDate *string
	if !item.ProjectID.IsZero() {
		s := item.ProjectID.String()
		prjID = &s
	}
	if !item.AssigneeID.IsZero() {
		s := item.AssigneeID.String()
		assigneeID = &s
	}
	if item.DueDate != "" {
		s := item.DueDate
		dueDate = &s
	}
	if item.PlannedDate != "" {
		s := item.PlannedDate
		plannedDate = &s
	}
	var details *generated.WorkItemDetails
	if d := item.Details; d != nil {
		details = &generated.WorkItemDetails{
			AgentId: d.AgentID.String(), AgentName: d.AgentName, Kind: (*generated.WorkItemDetailsKind)(d.Kind),
			Criteria: d.Criteria, Branch: d.Branch,
		}
		if d.ManagedParent {
			parent := item.ParentID.String()
			details.ParentId = &parent
		}
		if d.Checklist != nil {
			entries := make([]generated.WorkItemChecklistEntry, 0, len(*d.Checklist))
			for _, entry := range *d.Checklist {
				entries = append(entries, generated.WorkItemChecklistEntry{Title: entry.Title, Done: entry.Done})
			}
			details.Checklist = &entries
		}
	}
	return generated.WorkItem{
		Details:      details,
		Id:           item.ID.String(),
		WorkspaceId:  item.WorkspaceID.String(),
		ProjectId:    prjID,
		Title:        item.Title,
		Description:  item.Description,
		Status:       generated.WorkItemStatus(item.Status),
		Priority:     generated.WorkItemPriority(item.Priority),
		AssigneeId:   assigneeID,
		DueDate:      dueDate,
		PlannedDate:  plannedDate,
		PersonalOnly: item.PersonalOnly,
		Tags:         tags,
		CreatedBy:    item.CreatedBy.String(),
		CompletedAt:  item.CompletedAt,
		CreatedAt:    item.CreatedAt,
		UpdatedAt:    item.UpdatedAt,
	}
}

func toProjectSourceDTO(src projects.ProjectSource) generated.ProjectSource {
	return generated.ProjectSource{
		Id:                src.ID.String(),
		WorkspaceId:       src.WorkspaceID.String(),
		ProjectId:         src.ProjectID.String(),
		Kind:              generated.ProjectSourceKind(src.Kind),
		Label:             src.Label,
		Locator:           src.Locator,
		NormalizedLocator: src.NormalizedLocator,
		Branch:            src.Branch,
		DeviceLabel:       src.DeviceLabel,
		SyncState:         generated.ProjectSourceSyncState(src.SyncState),
		CreatedBy:         src.CreatedBy.String(),
		CreatedAt:         src.CreatedAt,
		UpdatedAt:         src.UpdatedAt,
	}
}
