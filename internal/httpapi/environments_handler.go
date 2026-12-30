package httpapi

import (
	"context"

	"solomast/internal/httpapi/generated"
)

// ListProjectEnvironments exposes the service directory and one page of deployment history.
func (h *apiHandler) ListProjectEnvironments(ctx context.Context, req generated.ListProjectEnvironmentsRequestObject) (generated.ListProjectEnvironmentsResponseObject, error) {
	svc, err := h.requireProjectsService()
	if err != nil {
		return nil, err
	}
	scope, err := readProjectScope(ctx, req.WorkspaceId, req.ProjectId)
	if err != nil {
		return nil, err
	}
	var offset int32
	if req.Params.Offset != nil {
		offset = *req.Params.Offset
	}
	data, err := svc.ReadEnvironments(ctx, scope, derefString(req.Params.ServiceId), offset)
	if err != nil {
		return nil, err
	}
	out := generated.ListProjectEnvironments200JSONResponse{Services: []generated.EnvironmentService{}, Deployments: []generated.DeploymentRecord{}, HasMore: data.HasMore}
	for _, v := range data.Services {
		out.Services = append(out.Services, generated.EnvironmentService{
			Id: string(v.ID), Revision: v.Revision, Environment: v.Environment, Service: v.Service, Device: v.Device, Url: v.URL, Port: v.Port,
			Method: v.Method, Repository: v.Repository, Branch: v.Branch, CurrentVersion: v.CurrentVersion, Commit: v.Commit,
			Health: generated.ReportedHealth(v.Health), CheckedAt: v.CheckedAt, CheckedBy: v.CheckedBy, LastAction: v.LastAction,
			LastResult: v.LastResult, LastTarget: v.LastTarget, LastAttemptAt: v.LastAttemptAt, AgentId: v.AgentID.String(), AgentName: v.AgentName, UpdatedAt: v.UpdatedAt,
		})
	}
	for _, r := range data.Deployments {
		v := r.Snapshot
		snapshot := generated.DeploymentSnapshot{
			Environment: v.Environment, Service: v.Service, Device: v.Device, Url: v.URL, Port: v.Port,
			Method: v.Method, Repository: v.Repository, Branch: v.Branch, Health: generated.ReportedHealth(v.Health), CheckedAt: v.CheckedAt,
			IterationId: string(v.IterationID), IterationTitle: v.IterationTitle, MilestoneId: string(v.MilestoneID), MilestoneTitle: v.MilestoneTitle,
			Items: []generated.ReleasedWorkItem{},
		}
		for _, item := range v.Items {
			snapshot.Items = append(snapshot.Items, generated.ReleasedWorkItem{Id: item.ID, Title: item.Title})
		}
		out.Deployments = append(out.Deployments, generated.DeploymentRecord{
			Id: string(r.ID), ServiceId: string(r.ServiceID), Revision: r.Revision, Action: generated.DeploymentRecordAction(r.Action),
			Result: generated.DeploymentRecordResult(r.Result), Source: generated.DeploymentRecordSource(r.Source), OccurredAt: r.OccurredAt,
			FromVersion: r.FromVersion, TargetVersion: r.TargetVersion, Commit: r.Commit, Notes: r.Notes, FailureReason: r.FailureReason,
			AgentId: r.AgentID.String(), AgentName: r.AgentName, Snapshot: snapshot,
		})
	}
	return out, nil
}
