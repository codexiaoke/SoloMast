package httpapi

import (
	"context"
	"solomast/internal/appstore"
	api "solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func (h *apiHandler) appOwner(ctx context.Context, workspace string) (appstore.Actor, error) {
	if h.apps == nil {
		return appstore.Actor{}, apperr.Unavailable("APP_DISABLED", "Application store unavailable.", nil)
	}
	if ctx.Value(secureDeviceRequest{}) != true {
		return appstore.Actor{}, insecureDevice()
	}
	user, _ := actorFromContext(ctx)
	if err := h.deviceAccess(ctx, user, workspace); err != nil {
		return appstore.Actor{}, err
	}
	return appstore.Actor{Workspace: id.WorkspaceID(workspace), User: user.UserID, Name: user.Username}, nil
}

func appRelease(r appstore.Release) api.AppRelease {
	out := api.AppRelease{App: r.App, Name: r.Name, Category: r.Category, Description: r.Description, Version: r.Version, Notes: r.Notes, Website: r.Website, MemoryMB: r.MemoryMB, DiskMB: r.DiskMB, Compose: r.Compose, Parameters: []api.AppParameter{}}
	for _, p := range r.Parameters {
		out.Parameters = append(out.Parameters, api.AppParameter{Key: p.Key, Label: p.Label, Type: p.Type, Default: p.Default, Advanced: p.Advanced, Options: p.Options})
	}
	return out
}

func appRevision(r appstore.Revision) api.AppRevision {
	return api.AppRevision{Author: r.Author, Revision: r.Revision, Compose: r.Compose, CreatedAt: r.CreatedAt, Release: appRelease(r.Release), Params: r.Params}
}

// ListAppStore returns an owner-only index without credential envelopes.
func (h *apiHandler) ListAppStore(ctx context.Context, req api.ListAppStoreRequestObject) (api.ListAppStoreResponseObject, error) {
	a, err := h.appOwner(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	index, err := h.apps.List(ctx, a)
	if err != nil {
		return nil, err
	}
	out := api.ListAppStore200JSONResponse{Instances: []api.AppInstance{}, Devices: []api.AppDevice{}, Sources: []api.AppSource{}}
	for _, src := range index.Sources {
		row := api.AppSource{Id: src.ID, Name: src.Name, Kind: src.Kind, Url: src.URL, UpdatedAt: src.UpdatedAt, Revision: src.Revision, Releases: []api.AppRelease{}}
		for _, r := range src.Releases {
			row.Releases = append(row.Releases, appRelease(r))
		}
		out.Sources = append(out.Sources, row)
	}
	for _, i := range index.Instances {
		out.Instances = append(out.Instances, api.AppInstance{Id: i.ID, App: i.App, Name: i.Name, SourceId: i.SourceID, SourceName: i.SourceName, DeviceId: i.DeviceID, Generation: i.Generation, State: i.State, Locked: i.Locked, Current: appRevision(i.Current)})
	}
	for _, host := range index.Devices {
		s := host.Snapshot
		out.Devices = append(out.Devices, api.AppDevice{Id: host.ID, Name: s.Host, Online: host.Online, Allowed: s.Apps && !s.Paused, Docker: s.Docker, Available: s.Available, Free: s.Free, Arch: s.Arch, System: s.System})
	}
	return out, nil
}

// ChangeAppStore separates masked previews from explicit one-key reads.
func (h *apiHandler) ChangeAppStore(ctx context.Context, req api.ChangeAppStoreRequestObject) (api.ChangeAppStoreResponseObject, error) {
	a, err := h.appOwner(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil || !b.Action.Valid() {
		return nil, apperr.InvalidArgument("APP_ACTION", "Invalid action.")
	}
	v, err := h.apps.Change(ctx, a, appstore.Change{Action: string(b.Action), ID: b.Id, Name: b.Name, SourceID: b.SourceId, Token: b.Token, URL: b.Url, Catalog: b.Catalog, DeviceID: b.DeviceId, App: b.App, Version: b.Version, Compose: b.Compose, Params: b.Params, Generation: b.Generation, Proof: b.Proof, Key: b.Key})
	if err != nil {
		return nil, err
	}
	out := api.ChangeAppStore200JSONResponse{Id: v.ID, State: v.State, Preview: v.Preview, Proof: v.Proof, Secret: v.Secret, Services: append([]string{}, v.Services...), Ports: append([]string{}, v.Ports...), Volumes: append([]string{}, v.Volumes...), History: []api.AppRevision{}}
	for _, r := range v.History {
		out.History = append(out.History, appRevision(r))
	}
	return out, nil
}
