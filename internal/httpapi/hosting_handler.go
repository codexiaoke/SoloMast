package httpapi

import (
	"context"
	"encoding/json"
	"time"

	api "solomast/internal/httpapi/generated"
	"solomast/internal/ingress"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func publicHosting(rows []ingress.Record, compact bool) ([]api.HostingRecord, error) {
	out := make([]api.HostingRecord, 0, len(rows))
	for _, r := range rows {
		if compact {
			r.Spec.Content = ""
			r.Spec.Pem = ""
		}
		data, err := json.Marshal(r.Spec)
		if err != nil {
			return nil, err
		}
		var spec api.HostingSpec
		if err = json.Unmarshal(data, &spec); err != nil {
			return nil, err
		}
		if r.Operation != "" {
			r.State = "busy"
			if time.Since(r.Updated) > 5*time.Minute {
				r.State = "unknown"
			}
		}
		out = append(out, api.HostingRecord{Id: r.ID, Spec: spec, Revision: r.Revision, Applied: r.Applied, UpdatedAt: r.Updated.UTC().Format(time.RFC3339), Author: r.Author, State: r.State})
	}
	return out, nil
}

// ListHosting never projects encrypted keys or uploaded files into list responses.
func (h *apiHandler) ListHosting(ctx context.Context, req api.ListHostingRequestObject) (api.ListHostingResponseObject, error) {
	a, e := h.appOwner(ctx, req.WorkspaceId)
	if e != nil {
		return nil, e
	}
	if h.hosting == nil {
		return nil, apperr.Unavailable("HOSTING_DISABLED", "Hosting unavailable.", nil)
	}
	records, e := h.hosting.Store.List(ctx, a)
	if e != nil {
		return nil, e
	}
	rows, e := publicHosting(records, true)
	return api.ListHosting200JSONResponse{Records: rows}, e
}

// ChangeHosting exposes only scoped resource operations to the device owner.
func (h *apiHandler) ChangeHosting(ctx context.Context, req api.ChangeHostingRequestObject) (api.ChangeHostingResponseObject, error) {
	a, e := h.appOwner(ctx, req.WorkspaceId)
	if e != nil {
		return nil, e
	}
	if h.hosting == nil {
		return nil, apperr.Unavailable("HOSTING_DISABLED", "Hosting unavailable.", nil)
	}
	b := req.Body
	c := ingress.Change{Action: string(b.Action), ID: b.Id, Revision: b.Revision, Version: b.Version, PrivateKey: b.PrivateKey, Password: b.Password}
	if b.Spec != nil {
		raw, err := json.Marshal(b.Spec)
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &c.Spec); err != nil {
			return nil, err
		}
		if c.Spec.ProjectID != "" {
			svc, err := h.requireProjectsService()
			if err != nil {
				return nil, err
			}
			key, err := id.ParseProject(c.Spec.ProjectID)
			if err != nil {
				return nil, apperr.InvalidArgument("HOSTING_INVALID", "Invalid project.")
			}
			if _, err = svc.GetProject(ctx, a.User, a.Workspace, key); err != nil {
				return nil, err
			}
		}
	}
	v, e := h.hosting.Change(ctx, a, c)
	if e != nil {
		return nil, e
	}
	rows, e := publicHosting(v.History, false)
	return api.ChangeHosting200JSONResponse{Id: v.ID, State: v.State, Text: v.Text, History: rows}, e
}
