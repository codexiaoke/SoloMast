package httpapi

import (
	"context"

	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/system"
)

// ListBackgroundTasks lists paginated workspace background tasks for the caller.
func (h *apiHandler) ListBackgroundTasks(
	ctx context.Context,
	request generated.ListBackgroundTasksRequestObject,
) (generated.ListBackgroundTasksResponseObject, error) {
	svc, err := h.requireSystemService()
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

	var statusFilter *system.TaskStatus
	if request.Params.Status != nil {
		st := system.TaskStatus(*request.Params.Status)
		statusFilter = &st
	}
	var projectID id.ProjectID
	if request.Params.ProjectId != nil && *request.Params.ProjectId != "" {
		projectID, err = id.ParseProject(*request.Params.ProjectId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
		}
	}
	var ideaID id.IdeaID
	if request.Params.IdeaId != nil && *request.Params.IdeaId != "" {
		ideaID, err = id.ParseIdea(*request.Params.IdeaId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_IDEA_ID", "Invalid idea identifier.")
		}
	}

	page, err := svc.ListTasks(ctx, actor.UserID, system.ListTasksFilter{
		WorkspaceID: wsID,
		Status:      statusFilter,
		Kind:        derefString(request.Params.Kind),
		ProjectID:   projectID,
		IdeaID:      ideaID,
		Limit:       derefInt(request.Params.Limit),
		Offset:      derefInt(request.Params.Offset),
	})
	if err != nil {
		return nil, err
	}

	items := make([]generated.BackgroundTask, 0, len(page.Items))
	for _, task := range page.Items {
		items = append(items, toBackgroundTaskDTO(task))
	}
	return generated.ListBackgroundTasks200JSONResponse{
		Items:  items,
		Total:  int(page.Total),
		Limit:  page.Limit,
		Offset: page.Offset,
	}, nil
}

// GetBackgroundTask returns details of one tracked background task.
func (h *apiHandler) GetBackgroundTask(
	ctx context.Context,
	request generated.GetBackgroundTaskRequestObject,
) (generated.GetBackgroundTaskResponseObject, error) {
	svc, err := h.requireSystemService()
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
	taskID, err := id.ParseTask(request.TaskId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_TASK_ID", "Invalid task identifier.")
	}

	task, err := svc.GetTask(ctx, actor.UserID, wsID, taskID)
	if err != nil {
		return nil, err
	}
	return generated.GetBackgroundTask200JSONResponse(toBackgroundTaskDTO(task)), nil
}

// CancelBackgroundTask requests cancellation of a queued or running task.
func (h *apiHandler) CancelBackgroundTask(
	ctx context.Context,
	request generated.CancelBackgroundTaskRequestObject,
) (generated.CancelBackgroundTaskResponseObject, error) {
	svc, err := h.requireSystemService()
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
	taskID, err := id.ParseTask(request.TaskId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_TASK_ID", "Invalid task identifier.")
	}

	task, err := svc.RequestCancelTask(ctx, actor.UserID, wsID, taskID)
	if err != nil {
		return nil, err
	}
	return generated.CancelBackgroundTask200JSONResponse(toBackgroundTaskDTO(task)), nil
}

func toBackgroundTaskDTO(task system.BackgroundTask) generated.BackgroundTask {
	res := task.Result
	if res == nil {
		res = map[string]any{}
	}
	var progress *int
	if task.Progress != nil {
		p := int(*task.Progress)
		progress = &p
	}
	var prjID, ideaID *string
	if !task.ProjectID.IsZero() {
		s := task.ProjectID.String()
		prjID = &s
	}
	if !task.IdeaID.IsZero() {
		s := task.IdeaID.String()
		ideaID = &s
	}
	return generated.BackgroundTask{
		Id:                task.ID.String(),
		WorkspaceId:       task.WorkspaceID.String(),
		OperationId:       task.OperationID.String(),
		Kind:              task.Kind,
		Queue:             task.Queue,
		Title:             task.Title,
		Status:            generated.BackgroundTaskStatus(task.Status),
		CurrentStep:       task.CurrentStep,
		Progress:          progress,
		ResourceType:      task.ResourceType,
		ResourceId:        task.ResourceID,
		ProjectId:         prjID,
		IdeaId:            ideaID,
		ActorId:           task.ActorID.String(),
		Result:            res,
		ErrorCode:         task.ErrorCode,
		ErrorMessage:      task.ErrorMessage,
		Attempts:          int(task.Attempts),
		StartedAt:         task.StartedAt,
		FinishedAt:        task.FinishedAt,
		CancelRequestedAt: task.CancelRequestedAt,
		CreatedAt:         task.CreatedAt,
		UpdatedAt:         task.UpdatedAt,
	}
}
