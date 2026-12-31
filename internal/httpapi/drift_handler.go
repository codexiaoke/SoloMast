package httpapi

import (
	"context"
	"time"

	"solomast/internal/configs"
	api "solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func (h *apiHandler) driftActor(ctx context.Context, ws string) (configs.Actor, error) {
	if ctx.Value(secureDeviceRequest{}) != true {
		return configs.Actor{}, insecureDevice()
	}
	actor, _ := actorFromContext(ctx)
	if err := h.deviceAccess(ctx, actor, ws); err != nil {
		return configs.Actor{}, err
	}
	if h.drift == nil {
		return configs.Actor{}, apperr.Unavailable("DRIFT_DISABLED", "Drift unavailable.", nil)
	}
	return configs.Actor{Workspace: id.WorkspaceID(ws), User: actor.UserID}, nil
}

// ListDrift exposes only verified, display-safe observations and decisions.
func (h *apiHandler) ListDrift(ctx context.Context, r api.ListDriftRequestObject) (api.ListDriftResponseObject, error) {
	a, err := h.driftActor(ctx, r.WorkspaceId)
	if err != nil {
		return nil, err
	}
	out, err := h.driftSnapshot(ctx, a)
	if err != nil {
		return nil, err
	}
	return api.ListDrift200JSONResponse(out), nil
}

// ChangeDrift accepts a decision, never a client-supplied reading or target value.
func (h *apiHandler) ChangeDrift(ctx context.Context, r api.ChangeDriftRequestObject) (api.ChangeDriftResponseObject, error) {
	a, err := h.driftActor(ctx, r.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := r.Body
	if b == nil || !b.Action.Valid() {
		return nil, apperr.InvalidArgument("DRIFT_INVALID", "Invalid decision.")
	}
	err = h.drift.Change(ctx, a, configs.DriftChange{DeviceID: b.DeviceId, ID: b.Id, Action: string(b.Action), Revision: b.Revision, Policy: b.Policy, StartHour: b.StartHour, EndHour: b.EndHour})
	if err != nil {
		return nil, err
	}
	out, err := h.driftSnapshot(ctx, a)
	if err != nil {
		return nil, err
	}
	return api.ChangeDrift200JSONResponse(out), nil
}

func (h *apiHandler) driftSnapshot(ctx context.Context, a configs.Actor) (api.DriftSnapshot, error) {
	out := api.DriftSnapshot{Hosts: []api.DriftHost{}}
	hosts, err := h.drift.Read(ctx, a)
	if err != nil {
		return out, err
	}
	for _, host := range hosts {
		d := api.DriftHost{DeviceId: host.DeviceID, Name: host.Name, Allowed: host.Allowed, Enabled: host.Authorized, Online: host.Online, Issue: host.Issue, Items: []api.DriftItem{}}
		if host.CheckedAt != nil {
			d.CheckedAt = host.CheckedAt.UTC().Format(time.RFC3339)
		}
		for _, i := range host.Items {
			r := i.Reading
			name, focus := r.Name, r.Owner
			if focus == "" && i.Expected != "" {
				focus = i.ID
			}
			if focus == "" {
				focus = host.DeviceID
			}
			if i.Source.Label != "" {
				name = i.Source.Label
				if r.Kind == "docker" {
					name += " · " + r.Name
				}
			}
			item := api.DriftItem{Id: i.ID, Name: name, Kind: r.Kind, Actual: r.Actual, Expected: i.Expected, ActualPorts: r.Ports, ExpectedPorts: i.ExpectedPorts, Confirmed: i.Confirmed,
				Focus: focus, Project: i.Project, Environment: i.Source.Environment, State: i.State(), Policy: i.Policy,
				StartHour: i.StartHour, EndHour: i.EndHour, Failures: i.Failures, Revision: i.Revision, Version: i.Version,
				FoundAt: i.FoundAt.Format(time.RFC3339), CheckedAt: i.CheckedAt.Format(time.RFC3339),
				Writable: i.Writable(), Protected: i.Source.Protected, History: []api.DriftEvent{}}
			for _, e := range i.History {
				item.History = append(item.History, api.DriftEvent{At: e.At.Format(time.RFC3339), Actor: e.Actor.String(), Action: e.Action, Version: e.Version, Expected: e.Expected, Actual: e.Actual})
			}
			d.Items = append(d.Items, item)
		}
		out.Hosts = append(out.Hosts, d)
	}
	return out, nil
}
