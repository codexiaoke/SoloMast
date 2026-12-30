package httpapi

import (
	"context"

	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/projects"
)

func (h *apiHandler) requireProjectsService() (*projects.Service, error) {
	if h.projects == nil {
		return nil, apperr.Unavailable("PROJECTS_UNAVAILABLE", "Projects service is not configured.", nil)
	}
	return h.projects, nil
}

// ListIdeas lists and filters workspace-scoped ideas for the authenticated caller.
func (h *apiHandler) ListIdeas(
	ctx context.Context,
	request generated.ListIdeasRequestObject,
) (generated.ListIdeasResponseObject, error) {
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

	var statusFilter *projects.IdeaStatus
	if request.Params.Status != nil {
		st := projects.IdeaStatus(*request.Params.Status)
		statusFilter = &st
	}

	page, err := svc.ListIdeas(ctx, actor.UserID, projects.ListIdeasFilter{
		WorkspaceID: wsID,
		Status:      statusFilter,
		Category:    request.Params.Category,
		Tag:         request.Params.Tag,
		Starred:     request.Params.Starred,
		Pinned:      request.Params.Pinned,
		Query:       request.Params.Q,
		Limit:       derefInt(request.Params.Limit),
		Offset:      derefInt(request.Params.Offset),
	})
	if err != nil {
		return nil, err
	}

	items := make([]generated.Idea, 0, len(page.Items))
	for _, idea := range page.Items {
		items = append(items, toIdeaDTO(idea))
	}
	return generated.ListIdeas200JSONResponse{
		Items:  items,
		Total:  int(page.Total),
		Limit:  page.Limit,
		Offset: page.Offset,
	}, nil
}

// CreateIdea captures a new idea in the target workspace.
func (h *apiHandler) CreateIdea(
	ctx context.Context,
	request generated.CreateIdeaRequestObject,
) (generated.CreateIdeaResponseObject, error) {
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

	var tags []string
	if request.Body.Tags != nil {
		tags = *request.Body.Tags
	}
	var categoryID id.CategoryID
	if request.Body.CategoryId != nil && *request.Body.CategoryId != "" {
		parsed, parseErr := id.ParseCategory(*request.Body.CategoryId)
		if parseErr != nil {
			return nil, apperr.InvalidArgument("INVALID_CATEGORY_ID", "Invalid idea category identifier.")
		}
		categoryID = parsed
	}

	created, err := svc.CreateIdea(ctx, projects.CreateIdeaInput{
		ActorID:     actor.UserID,
		WorkspaceID: wsID,
		Title:       request.Body.Title,
		Summary:     derefString(request.Body.Summary),
		CategoryID:  categoryID,
		Category:    derefString(request.Body.Category),
		Tags:        tags,
		Starred:     derefBool(request.Body.Starred),
		Pinned:      derefBool(request.Body.Pinned),
		IPAddr:      requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateIdea201JSONResponse(toIdeaDTO(created)), nil
}

// GetIdea returns a single idea within the target workspace.
func (h *apiHandler) GetIdea(
	ctx context.Context,
	request generated.GetIdeaRequestObject,
) (generated.GetIdeaResponseObject, error) {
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
	ideaID, err := id.ParseIdea(request.IdeaId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_IDEA_ID", "Invalid idea identifier.")
	}

	idea, err := svc.GetIdea(ctx, actor.UserID, wsID, ideaID)
	if err != nil {
		return nil, err
	}
	return generated.GetIdea200JSONResponse(toIdeaDTO(idea)), nil
}

// UpdateIdea partially updates an idea's fields, flags, or lifecycle status.
func (h *apiHandler) UpdateIdea(
	ctx context.Context,
	request generated.UpdateIdeaRequestObject,
) (generated.UpdateIdeaResponseObject, error) {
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
	ideaID, err := id.ParseIdea(request.IdeaId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_IDEA_ID", "Invalid idea identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	var status *projects.IdeaStatus
	if request.Body.Status != nil {
		st := projects.IdeaStatus(*request.Body.Status)
		status = &st
	}
	var categoryID *id.CategoryID
	if request.Body.CategoryId != nil {
		if *request.Body.CategoryId == "" {
			empty := id.CategoryID("")
			categoryID = &empty
		} else {
			parsed, parseErr := id.ParseCategory(*request.Body.CategoryId)
			if parseErr != nil {
				return nil, apperr.InvalidArgument("INVALID_CATEGORY_ID", "Invalid idea category identifier.")
			}
			categoryID = &parsed
		}
	}

	updated, err := svc.UpdateIdea(ctx, projects.UpdateIdeaInput{
		ActorID:     actor.UserID,
		WorkspaceID: wsID,
		IdeaID:      ideaID,
		Title:       request.Body.Title,
		Summary:     request.Body.Summary,
		CategoryID:  categoryID,
		Category:    request.Body.Category,
		Tags:        request.Body.Tags,
		Status:      status,
		Starred:     request.Body.Starred,
		Pinned:      request.Body.Pinned,
		IPAddr:      requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateIdea200JSONResponse(toIdeaDTO(updated)), nil
}

// ConvertIdeaToProject idempotently converts an idea into a managed project,
// returning 201 on creation and 200 when returning an already linked project.
func (h *apiHandler) ConvertIdeaToProject(
	ctx context.Context,
	request generated.ConvertIdeaToProjectRequestObject,
) (generated.ConvertIdeaToProjectResponseObject, error) {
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
	ideaID, err := id.ParseIdea(request.IdeaId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_IDEA_ID", "Invalid idea identifier.")
	}

	in := projects.ConvertIdeaInput{
		ActorID:     actor.UserID,
		WorkspaceID: wsID,
		IdeaID:      ideaID,
		IPAddr:      requestMetaFromContext(ctx).IPAddr,
	}
	if request.Body != nil {
		in.Name = derefString(request.Body.Name)
		in.Slug = derefString(request.Body.Slug)
		in.Summary = derefString(request.Body.Summary)
		if request.Body.Stage != nil {
			in.Stage = projects.ProjectStage(*request.Body.Stage)
		}
		if request.Body.Visibility != nil {
			in.Visibility = projects.ProjectVisibility(*request.Body.Visibility)
		}
	}

	res, err := svc.ConvertIdea(ctx, in)
	if err != nil {
		return nil, err
	}

	dto := generated.ConvertIdeaResponse{
		ProjectId: res.ProjectID.String(),
		Created:   res.Created,
		Project:   toProjectDTO(res.Project),
	}
	if res.Created {
		return generated.ConvertIdeaToProject201JSONResponse(dto), nil
	}
	return generated.ConvertIdeaToProject200JSONResponse(dto), nil
}

// ListIdeaCategories lists persisted custom idea categories in a workspace.
func (h *apiHandler) ListIdeaCategories(
	ctx context.Context,
	request generated.ListIdeaCategoriesRequestObject,
) (generated.ListIdeaCategoriesResponseObject, error) {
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

	cats, err := svc.ListIdeaCategories(ctx, actor.UserID, wsID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.IdeaCategory, 0, len(cats))
	for _, cat := range cats {
		items = append(items, toIdeaCategoryDTO(cat))
	}
	return generated.ListIdeaCategories200JSONResponse{Items: items}, nil
}

// CreateIdeaCategory creates a workspace-scoped custom idea category.
func (h *apiHandler) CreateIdeaCategory(
	ctx context.Context,
	request generated.CreateIdeaCategoryRequestObject,
) (generated.CreateIdeaCategoryResponseObject, error) {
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

	created, err := svc.CreateIdeaCategory(ctx, projects.CreateIdeaCategoryInput{
		ActorID:     actor.UserID,
		WorkspaceID: wsID,
		Name:        request.Body.Name,
		SortOrder:   derefInt(request.Body.SortOrder),
		IPAddr:      requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateIdeaCategory201JSONResponse(toIdeaCategoryDTO(created)), nil
}

// UpdateIdeaCategory renames or reorders an existing workspace-scoped idea category.
func (h *apiHandler) UpdateIdeaCategory(
	ctx context.Context,
	request generated.UpdateIdeaCategoryRequestObject,
) (generated.UpdateIdeaCategoryResponseObject, error) {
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
	catID, err := id.ParseCategory(request.CategoryId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_CATEGORY_ID", "Invalid idea category identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	updated, err := svc.UpdateIdeaCategory(ctx, projects.UpdateIdeaCategoryInput{
		ActorID:     actor.UserID,
		WorkspaceID: wsID,
		CategoryID:  catID,
		Name:        request.Body.Name,
		SortOrder:   request.Body.SortOrder,
		IPAddr:      requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateIdeaCategory200JSONResponse(toIdeaCategoryDTO(updated)), nil
}

// DeleteIdeaCategory deletes an idea category and clears it from linked ideas.
func (h *apiHandler) DeleteIdeaCategory(
	ctx context.Context,
	request generated.DeleteIdeaCategoryRequestObject,
) (generated.DeleteIdeaCategoryResponseObject, error) {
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
	catID, err := id.ParseCategory(request.CategoryId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_CATEGORY_ID", "Invalid idea category identifier.")
	}

	if err := svc.DeleteIdeaCategory(ctx, actor.UserID, wsID, catID, requestMetaFromContext(ctx).IPAddr); err != nil {
		return nil, err
	}
	return generated.DeleteIdeaCategory204Response{}, nil
}

// ListProjects lists and filters projects within the target workspace.
func (h *apiHandler) ListProjects(
	ctx context.Context,
	request generated.ListProjectsRequestObject,
) (generated.ListProjectsResponseObject, error) {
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

	var stageFilter *projects.ProjectStage
	if request.Params.Stage != nil {
		st := projects.ProjectStage(*request.Params.Stage)
		stageFilter = &st
	}

	page, err := svc.ListProjects(ctx, actor.UserID, projects.ListProjectsFilter{
		WorkspaceID: wsID,
		Stage:       stageFilter,
		Query:       request.Params.Q,
		Limit:       derefInt(request.Params.Limit),
		Offset:      derefInt(request.Params.Offset),
	})
	if err != nil {
		return nil, err
	}

	items := make([]generated.Project, 0, len(page.Items))
	for _, prj := range page.Items {
		items = append(items, toProjectDTO(prj))
	}
	return generated.ListProjects200JSONResponse{
		Items:  items,
		Total:  int(page.Total),
		Limit:  page.Limit,
		Offset: page.Offset,
	}, nil
}

// CreateProject directly registers a new project without going through the idea pool.
func (h *apiHandler) CreateProject(
	ctx context.Context,
	request generated.CreateProjectRequestObject,
) (generated.CreateProjectResponseObject, error) {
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

	in := projects.CreateProjectInput{
		ActorID:     actor.UserID,
		WorkspaceID: wsID,
		Name:        request.Body.Name,
		Slug:        derefString(request.Body.Slug),
		Summary:     derefString(request.Body.Summary),
		RepoURL:     derefString(request.Body.RepoUrl),
		IPAddr:      requestMetaFromContext(ctx).IPAddr,
	}
	if request.Body.Stage != nil {
		in.Stage = projects.ProjectStage(*request.Body.Stage)
	}
	if request.Body.Visibility != nil {
		in.Visibility = projects.ProjectVisibility(*request.Body.Visibility)
	}
	if request.Body.Metadata != nil {
		in.Metadata = *request.Body.Metadata
	}

	created, err := svc.CreateProject(ctx, in)
	if err != nil {
		return nil, err
	}
	return generated.CreateProject201JSONResponse(toProjectDTO(created)), nil
}

// GetProject returns a single project within the target workspace.
func (h *apiHandler) GetProject(
	ctx context.Context,
	request generated.GetProjectRequestObject,
) (generated.GetProjectResponseObject, error) {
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
	projectID, err := id.ParseProject(request.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
	}

	prj, err := svc.GetProject(ctx, actor.UserID, wsID, projectID)
	if err != nil {
		return nil, err
	}
	return generated.GetProject200JSONResponse(toProjectDTO(prj)), nil
}

// UpdateProject updates a project's metadata, repository URL, or lifecycle stage.
func (h *apiHandler) UpdateProject(
	ctx context.Context,
	request generated.UpdateProjectRequestObject,
) (generated.UpdateProjectResponseObject, error) {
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
	projectID, err := id.ParseProject(request.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	var stage *projects.ProjectStage
	if request.Body.Stage != nil {
		st := projects.ProjectStage(*request.Body.Stage)
		stage = &st
	}
	var visibility *projects.ProjectVisibility
	if request.Body.Visibility != nil {
		v := projects.ProjectVisibility(*request.Body.Visibility)
		visibility = &v
	}

	updated, err := svc.UpdateProject(ctx, projects.UpdateProjectInput{
		ActorID:     actor.UserID,
		WorkspaceID: wsID,
		ProjectID:   projectID,
		Name:        request.Body.Name,
		Slug:        request.Body.Slug,
		Summary:     request.Body.Summary,
		Stage:       stage,
		Visibility:  visibility,
		RepoURL:     request.Body.RepoUrl,
		Metadata:    request.Body.Metadata,
		IPAddr:      requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateProject200JSONResponse(toProjectDTO(updated)), nil
}

// ListProjectMemories returns memory records attached to a project, including
// originating idea context and carried-over research reports.
func (h *apiHandler) ListProjectMemories(
	ctx context.Context,
	request generated.ListProjectMemoriesRequestObject,
) (generated.ListProjectMemoriesResponseObject, error) {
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
	projectID, err := id.ParseProject(request.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
	}

	memories, err := svc.ListProjectMemories(ctx, actor.UserID, wsID, projectID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.ProjectMemory, 0, len(memories))
	for _, mem := range memories {
		items = append(items, toProjectMemoryDTO(mem))
	}
	return generated.ListProjectMemories200JSONResponse{Items: items}, nil
}

// CreateProjectMemory appends a manual handover, decision, or note to project memory.
func (h *apiHandler) CreateProjectMemory(
	ctx context.Context,
	request generated.CreateProjectMemoryRequestObject,
) (generated.CreateProjectMemoryResponseObject, error) {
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
	projectID, err := id.ParseProject(request.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	var meta map[string]any
	if request.Body.Metadata != nil {
		meta = *request.Body.Metadata
	}

	created, err := svc.CreateProjectMemory(ctx, projects.CreateProjectMemoryInput{
		ActorID:     actor.UserID,
		WorkspaceID: wsID,
		ProjectID:   projectID,
		Kind:        projects.ProjectMemoryKind(request.Body.Kind),
		Title:       request.Body.Title,
		Content:     request.Body.Content,
		Confirmed:   request.Body.Confirmed,
		Metadata:    meta,
		IPAddr:      requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateProjectMemory201JSONResponse(toProjectMemoryDTO(created)), nil
}

func toProjectMemoryDTO(mem projects.ProjectMemory) generated.ProjectMemory {
	meta := mem.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	return generated.ProjectMemory{
		Id:          mem.ID.String(),
		WorkspaceId: mem.WorkspaceID.String(),
		ProjectId:   mem.ProjectID.String(),
		Kind:        generated.ProjectMemoryKind(mem.Kind),
		Title:       mem.Title,
		Content:     mem.Content,
		SourceType:  mem.SourceType,
		SourceId:    mem.SourceID,
		Confirmed:   mem.Confirmed,
		Metadata:    meta,
		CreatedBy:   mem.CreatedBy.String(),
		CreatedAt:   mem.CreatedAt,
		UpdatedAt:   mem.UpdatedAt,
	}
}

func toIdeaDTO(idea projects.Idea) generated.Idea {
	tags := idea.Tags
	if tags == nil {
		tags = []string{}
	}
	var prjID *string
	if !idea.ProjectID.IsZero() {
		s := idea.ProjectID.String()
		prjID = &s
	}
	var catID *string
	if !idea.CategoryID.IsZero() {
		s := idea.CategoryID.String()
		catID = &s
	}
	return generated.Idea{
		Id:          idea.ID.String(),
		WorkspaceId: idea.WorkspaceID.String(),
		Title:       idea.Title,
		Summary:     idea.Summary,
		CategoryId:  catID,
		Category:    idea.Category,
		Tags:        tags,
		Status:      generated.IdeaStatus(idea.Status),
		Starred:     idea.Starred,
		Pinned:      idea.Pinned,
		ProjectId:   prjID,
		CreatedBy:   idea.CreatedBy.String(),
		CreatedAt:   idea.CreatedAt,
		UpdatedAt:   idea.UpdatedAt,
	}
}

func toIdeaCategoryDTO(cat projects.IdeaCategory) generated.IdeaCategory {
	return generated.IdeaCategory{
		Id:          cat.ID.String(),
		WorkspaceId: cat.WorkspaceID.String(),
		Name:        cat.Name,
		SortOrder:   cat.SortOrder,
		IdeaCount:   int(cat.IdeaCount),
		CreatedBy:   cat.CreatedBy.String(),
		CreatedAt:   cat.CreatedAt,
		UpdatedAt:   cat.UpdatedAt,
	}
}

func toProjectDTO(prj projects.Project) generated.Project {
	meta := prj.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	var srcIdea *string
	if !prj.SourceIdeaID.IsZero() {
		s := prj.SourceIdeaID.String()
		srcIdea = &s
	}
	return generated.Project{
		Id:           prj.ID.String(),
		WorkspaceId:  prj.WorkspaceID.String(),
		Name:         prj.Name,
		Slug:         prj.Slug,
		Summary:      prj.Summary,
		Stage:        generated.ProjectStage(prj.Stage),
		Visibility:   generated.ProjectVisibility(prj.Visibility),
		RepoUrl:      prj.RepoURL,
		Metadata:     meta,
		SourceIdeaId: srcIdea,
		CreatedBy:    prj.CreatedBy.String(),
		CreatedAt:    prj.CreatedAt,
		UpdatedAt:    prj.UpdatedAt,
	}
}

func derefInt(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

func derefBool(v *bool) bool {
	if v == nil {
		return false
	}
	return *v
}
