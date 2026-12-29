package httpapi

import (
	"context"

	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/system"
)

func (h *apiHandler) requireSystemService() (*system.Service, error) {
	if h.system == nil {
		return nil, apperr.Unavailable("TIMELINE_UNAVAILABLE", "Timeline service is not configured.", nil)
	}
	return h.system, nil
}

// ListTimelineEvents returns filtered, paginated timeline events for a workspace.
func (h *apiHandler) ListTimelineEvents(
	ctx context.Context,
	request generated.ListTimelineEventsRequestObject,
) (generated.ListTimelineEventsResponseObject, error) {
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

	var projectID id.ProjectID
	if request.Params.ProjectId != nil && *request.Params.ProjectId != "" {
		projectID, err = id.ParseProject(*request.Params.ProjectId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
		}
	}

	var operationID id.OperationID
	if request.Params.OperationId != nil && *request.Params.OperationId != "" {
		operationID, err = id.ParseOperation(*request.Params.OperationId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_OPERATION_ID", "Invalid operation identifier.")
		}
	}

	page, err := svc.ListTimeline(ctx, actor.UserID, system.ListTimelineFilter{
		WorkspaceID: wsID,
		ProjectID:   projectID,
		OperationID: operationID,
		EventType:   derefString(request.Params.EventType),
		From:        request.Params.From,
		To:          request.Params.To,
		Limit:       derefInt(request.Params.Limit),
		Offset:      derefInt(request.Params.Offset),
	})
	if err != nil {
		return nil, err
	}

	items := make([]generated.TimelineEvent, 0, len(page.Items))
	for _, ev := range page.Items {
		items = append(items, toTimelineEventDTO(ev))
	}
	return generated.ListTimelineEvents200JSONResponse{
		Items:  items,
		Total:  int(page.Total),
		Limit:  page.Limit,
		Offset: page.Offset,
	}, nil
}

func toTimelineEventDTO(ev system.TimelineEvent) generated.TimelineEvent {
	meta := ev.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	var opID, actorID, prjID *string
	if !ev.OperationID.IsZero() {
		s := ev.OperationID.String()
		opID = &s
	}
	if !ev.ActorID.IsZero() {
		s := ev.ActorID.String()
		actorID = &s
	}
	if !ev.ProjectID.IsZero() {
		s := ev.ProjectID.String()
		prjID = &s
	}
	return generated.TimelineEvent{
		Id:           ev.ID.String(),
		WorkspaceId:  ev.WorkspaceID.String(),
		OperationId:  opID,
		EventType:    ev.EventType,
		ActorId:      actorID,
		ProjectId:    prjID,
		ResourceType: ev.ResourceType,
		ResourceId:   ev.ResourceID,
		Summary:      ev.Summary,
		Metadata:     meta,
		OccurredAt:   ev.OccurredAt,
		ReceivedAt:   ev.ReceivedAt,
	}
}
