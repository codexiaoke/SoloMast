package httpapi

import (
	"context"
	"strings"

	"solomast/internal/configs"
	api "solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

type configBearer struct{}

func (h *apiHandler) configScope(ctx context.Context, w string) (id.WorkspaceID, error) {
	if h.configs == nil {
		return "", apperr.Unavailable("CONFIG_UNAVAILABLE", "Configuration storage unavailable.", nil)
	}
	if ctx.Value(secureDeviceRequest{}) != true {
		return "", apperr.Forbidden("CONFIG_HTTPS", "Use HTTPS or loopback.")
	}
	ws, err := id.ParseWorkspace(w)
	if err != nil {
		return "", configs.Invalid()
	}
	return ws, nil
}

func (h *apiHandler) configActor(ctx context.Context, w string) (configs.Actor, error) {
	ws, err := h.configScope(ctx, w)
	if err != nil {
		return configs.Actor{}, err
	}
	user, ok := actorFromContext(ctx)
	if !ok {
		return configs.Actor{}, configs.Denied()
	}
	return configs.Actor{Workspace: ws, User: user.UserID, Name: user.Username}, nil
}

func configRows(rows []configs.Revision) []api.ConfigRevision {
	out := make([]api.ConfigRevision, 0, len(rows))
	for _, r := range rows {
		out = append(out, api.ConfigRevision{Id: r.ID, Entry: api.ConfigEntry{Content: r.Entry.Content, Environment: r.Entry.Environment, Format: r.Entry.Format, Name: r.Entry.Name, ProjectId: r.Entry.ProjectID, Removed: r.Entry.Removed, ServiceId: r.Entry.ServiceID}, Revision: r.Revision, State: r.State, Author: r.Author, Reviewer: r.Reviewer, CreatedAt: r.CreatedAt})
	}
	return out
}

func configParam(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// ListConfigurations returns the selected scope and inherited layers.
func (h *apiHandler) ListConfigurations(ctx context.Context, r api.ListConfigurationsRequestObject) (api.ListConfigurationsResponseObject, error) {
	a, err := h.configActor(ctx, r.WorkspaceId)
	if err != nil {
		return nil, err
	}
	v, err := h.configs.List(ctx, a, configParam(r.Params.ProjectId))
	if err != nil {
		return nil, err
	}
	out := api.ListConfigurations200JSONResponse{CanManage: v.CanManage, Entries: configRows(v.Entries), Pending: configRows(v.Pending), Projects: []api.ConfigProject{}, Clients: []api.ConfigConsumer{}, Targets: []api.ConfigTarget{}}
	for _, p := range v.Projects {
		out.Projects = append(out.Projects, api.ConfigProject{Id: p.ID, Name: p.Name, Environments: p.Environments, Pending: p.Pending})
	}
	for _, t := range v.Targets {
		out.Targets = append(out.Targets, api.ConfigTarget{Id: t.ID, Environment: t.Environment, Service: t.Service, Version: t.Version, PollSeconds: t.PollSeconds, TokenDays: t.TokenDays, DirectWrites: t.DirectWrites})
	}
	for _, c := range v.Clients {
		out.Clients = append(out.Clients, api.ConfigConsumer{Id: c.ID, Environment: c.Environment, Service: c.Service, ServiceId: c.ServiceID, Label: c.Label, ExpiresAt: c.ExpiresAt, LastSeen: c.LastSeen, Applied: c.Applied, AppliedAt: c.AppliedAt, Reported: c.Reported, ReportedAt: c.ReportedAt, Result: c.Result})
	}
	return out, nil
}

func configInput(v api.ConfigEntry) configs.Entry {
	return configs.Entry{ProjectID: v.ProjectId, Environment: v.Environment, ServiceID: v.ServiceId, Name: v.Name, Content: v.Content, Format: v.Format, Removed: v.Removed}
}

// ChangeConfiguration previews or confirms an exact change or pending proposal.
func (h *apiHandler) ChangeConfiguration(ctx context.Context, r api.ChangeConfigurationRequestObject) (api.ChangeConfigurationResponseObject, error) {
	a, err := h.configActor(ctx, r.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := r.Body
	if b == nil {
		return nil, configs.Invalid()
	}
	v, err := h.configs.Change(ctx, a, configs.Change{Action: b.Action, Entry: configInput(b.Entry), BaseRevision: b.BaseRevision, Preview: b.Preview, ReviewID: b.ReviewId})
	if err != nil {
		return nil, err
	}
	out := api.ChangeConfiguration200JSONResponse{Approval: v.Approval, State: v.State, Preview: v.Preview, Impacts: []api.ConfigImpact{}}
	for _, t := range v.Impacts {
		out.Impacts = append(out.Impacts, api.ConfigImpact{ServiceId: t.ServiceID, Environment: t.Environment, Service: t.Service, Changed: t.Changed})
	}
	return out, nil
}

// ConfigurationHistory lists exact-scope history even after restoring inheritance.
func (h *apiHandler) ConfigurationHistory(ctx context.Context, r api.ConfigurationHistoryRequestObject) (api.ConfigurationHistoryResponseObject, error) {
	a, err := h.configActor(ctx, r.WorkspaceId)
	if err != nil {
		return nil, err
	}
	q := r.Params
	rows, err := h.configs.History(ctx, a, configs.Entry{ProjectID: configParam(q.ProjectId), Environment: configParam(q.Environment), ServiceID: configParam(q.ServiceId), Name: configParam(q.Name)})
	if err != nil {
		return nil, err
	}
	return api.ConfigurationHistory200JSONResponse{Items: configRows(rows)}, nil
}

// ConfigurationCredential never returns a previous reader token.
func (h *apiHandler) ConfigurationCredential(ctx context.Context, r api.ConfigurationCredentialRequestObject) (api.ConfigurationCredentialResponseObject, error) {
	a, err := h.configActor(ctx, r.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := r.Body
	if b == nil {
		return nil, configs.Invalid()
	}
	v, err := h.configs.Credential(ctx, a, configs.Credential{Action: b.Action, ProjectID: b.ProjectId, Environment: b.Environment, ServiceID: b.ServiceId, Label: b.Label, ClientID: b.ClientId})
	if err != nil {
		return nil, err
	}
	return api.ConfigurationCredential200JSONResponse{Id: v.ID, Token: &v.Token, ExpiresAt: v.ExpiresAt}, nil
}

// ReadRuntimeConfig requires a single-service bearer on every call, never a panel cookie.
func (h *apiHandler) ReadRuntimeConfig(ctx context.Context, r api.ReadRuntimeConfigRequestObject) (api.ReadRuntimeConfigResponseObject, error) {
	ws, err := h.configScope(ctx, r.WorkspaceId)
	if err != nil {
		return nil, err
	}
	header, _ := ctx.Value(configBearer{}).(string)
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok {
		return nil, apperr.Unauthenticated("CONFIG_TOKEN", "Application token required.")
	}
	if r.Body == nil {
		return nil, configs.Invalid()
	}
	v, err := h.configs.Runtime(ctx, ws, token, r.Body.Action, r.Body.Version)
	if err != nil {
		return nil, err
	}
	out := api.ReadRuntimeConfig200JSONResponse{Version: v.Version, Unchanged: v.Unchanged, PollSeconds: v.PollSeconds, Files: []api.ConfigFile{}}
	for _, f := range v.Files {
		out.Files = append(out.Files, api.ConfigFile(f))
	}
	return out, nil
}
