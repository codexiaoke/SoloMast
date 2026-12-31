package httpapi

import (
	"context"

	api "solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/topology"
)

func (h *apiHandler) topologyOwner(ctx context.Context, workspace string) (topology.Actor, error) {
	if ctx.Value(secureDeviceRequest{}) != true {
		return topology.Actor{}, insecureDevice()
	}
	user, _ := actorFromContext(ctx)
	// The combined graph must never be more widely readable than device and hosting inventories.
	if err := h.deviceAccess(ctx, user, workspace); err != nil {
		return topology.Actor{}, err
	}
	if h.topology == nil {
		return topology.Actor{}, apperr.Unavailable("TOPOLOGY_DISABLED", "Topology unavailable.", nil)
	}
	return topology.Actor{Workspace: id.WorkspaceID(workspace), User: user.UserID}, nil
}

// ListTopology exposes only display fields and confirmed references.
func (h *apiHandler) ListTopology(ctx context.Context, req api.ListTopologyRequestObject) (api.ListTopologyResponseObject, error) {
	a, err := h.topologyOwner(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	g, err := h.topology.Read(ctx, a, derefString(req.Params.Focus))
	if err != nil {
		return nil, err
	}
	out := api.ListTopology200JSONResponse{Nodes: make([]api.TopologyNode, 0, len(g.Nodes)), Edges: make([]api.TopologyEdge, 0, len(g.Edges)), Dependencies: g.Dependencies, Dependents: g.Dependents, Incomplete: g.Incomplete}
	for _, n := range g.Nodes {
		out.Nodes = append(out.Nodes, api.TopologyNode{Id: n.ID, Label: n.Label, Kind: n.Kind, Environment: n.Environment, State: n.State, UpdatedAt: n.UpdatedAt, Pending: n.Pending, Manual: n.Manual})
	}
	for _, e := range g.Edges {
		out.Edges = append(out.Edges, api.TopologyEdge{ConsumerId: e.Consumer, ProviderId: e.Provider, Relation: e.Relation, Source: e.Source, ManualId: e.ManualID, VerifiedAt: e.VerifiedAt, Version: e.Version})
	}
	return out, nil
}

// ChangeTopology only permits edits to explicit inventory annotations.
func (h *apiHandler) ChangeTopology(ctx context.Context, req api.ChangeTopologyRequestObject) (api.ChangeTopologyResponseObject, error) {
	a, err := h.topologyOwner(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return nil, apperr.InvalidArgument("TOPOLOGY_INVALID", "Missing change.")
	}
	key, err := h.topology.Change(ctx, a, topology.Change{Action: string(b.Action), ID: b.Id, Kind: b.Kind, Label: b.Label, Consumer: b.ConsumerId, Provider: b.ProviderId, Relation: b.Relation})
	if err != nil {
		return nil, err
	}
	return api.ChangeTopology200JSONResponse{Id: key}, nil
}
