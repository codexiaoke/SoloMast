package httpapi

import (
	"context"

	"solomast/internal/httpapi/generated"
)

// ListProjectIterations exposes project planning as a read-only workbench resource.
func (h *apiHandler) ListProjectIterations(ctx context.Context, req generated.ListProjectIterationsRequestObject) (generated.ListProjectIterationsResponseObject, error) {
	svc, err := h.requireProjectsService()
	if err != nil {
		return nil, err
	}
	scope, err := readProjectScope(ctx, req.WorkspaceId, req.ProjectId)
	if err != nil {
		return nil, err
	}
	plan, err := svc.ReadPlan(ctx, scope)
	if err != nil {
		return nil, err
	}
	out := generated.ListProjectIterations200JSONResponse{Iterations: []generated.ProjectIteration{}, Milestones: []generated.ProjectMilestone{}}
	for _, r := range plan.Iterations {
		item := generated.ProjectIteration{Id: string(r.ID), Version: r.Version, Title: r.Title, Goal: r.Goal, Status: generated.ProjectIterationStatus(r.Status), StartDate: r.StartDate, TargetDate: r.TargetDate,
			Blocker: r.Blocker, Delivery: r.Delivery, Acceptance: r.Acceptance, WorkItemIds: r.WorkItemIDs, Releases: []generated.IterationRelease{}, AgentId: r.AgentID.String(), AgentName: r.AgentName, UpdatedAt: r.UpdatedAt}
		for _, release := range r.Releases {
			record := generated.IterationRelease{Version: release.Version, Channel: release.Channel, PublishedOn: release.PublishedOn, Notes: release.Notes, Items: []generated.ReleasedWorkItem{}, AgentId: release.AgentID.String(), AgentName: release.AgentName}
			for _, task := range release.Items {
				record.Items = append(record.Items, generated.ReleasedWorkItem{Id: task.ID, Title: task.Title})
			}
			item.Releases = append(item.Releases, record)
		}
		out.Iterations = append(out.Iterations, item)
	}
	for _, m := range plan.Milestones {
		out.Milestones = append(out.Milestones, generated.ProjectMilestone{Id: string(m.ID), IterationId: string(m.IterationID), Version: m.Version, Title: m.Title,
			Status: generated.ProjectMilestoneStatus(m.Status), TargetDate: m.TargetDate, ReachedOn: m.ReachedOn, Result: m.Result, AgentId: m.AgentID.String(), AgentName: m.AgentName, UpdatedAt: m.UpdatedAt})
	}
	return out, nil
}
