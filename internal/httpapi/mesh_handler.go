package httpapi

import (
	"context"
	"strings"

	api "solomast/internal/httpapi/generated"
	"solomast/internal/mesh"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

type meshBearer struct{}

func (h *apiHandler) meshActor(ctx context.Context, ws string) (mesh.Actor, error) {
	if ctx.Value(secureDeviceRequest{}) != true {
		return mesh.Actor{}, insecureDevice()
	}
	user, _ := actorFromContext(ctx)
	if err := h.deviceAccess(ctx, user, ws); err != nil {
		return mesh.Actor{}, err
	}
	if h.mesh == nil {
		return mesh.Actor{}, apperr.Unavailable("MESH_DISABLED", "Network management unavailable.", nil)
	}
	return mesh.Actor{Workspace: id.WorkspaceID(ws), User: user.UserID}, nil
}

// ListVirtualNetworks returns owner-visible reservations and device receipts only.
func (h *apiHandler) ListVirtualNetworks(ctx context.Context, r api.ListVirtualNetworksRequestObject) (api.ListVirtualNetworksResponseObject, error) {
	a, err := h.meshActor(ctx, r.WorkspaceId)
	if err != nil {
		return nil, err
	}
	v, err := h.mesh.List(ctx, a)
	if err != nil {
		return nil, err
	}
	out := api.ListVirtualNetworks200JSONResponse{Networks: []api.VirtualNetwork{}, Members: []api.NetworkMember{}, AvailableCidrs: v.Available}
	for _, n := range v.Networks {
		relays := make([]api.ManagedRelay, 0, len(n.Relays))
		for _, r := range n.Relays {
			var budget *api.RelayBudget
			if b := r.Budget; b != nil {
				budget = &api.RelayBudget{Mbps: b.Mbps, QuotaMiB: b.QuotaMiB, Period: b.Period, Version: b.Version, UsedBytes: b.Used, HeldBytes: b.Held, SlotBytes: b.BySlot[r.ID], Applied: b.Applied, Exhausted: b.Exhausted, ResetAt: b.ResetAt, SampledAt: b.SampledAt}
			}
			relays = append(relays, api.ManagedRelay{DeviceId: r.DeviceID, Budget: budget, Node: r.Node, Id: r.ID, Peer: r.Peer, Binding: r.Binding, Version: r.Version, Enabled: r.Enabled, State: api.ManagedRelayState(r.State), SampledAt: r.SampledAt})
		}
		out.Networks = append(out.Networks, api.VirtualNetwork{Relays: relays, Id: n.ID, Name: n.Name, Cidr: n.CIDR, Destination: n.Destination, Configured: n.Destination != ""})
	}
	for _, m := range v.Members {
		out.Members = append(out.Members, api.NetworkMember{AllowTun: m.AllowTun, Id: m.ID, NetworkId: m.NetworkID, DeviceName: m.DeviceName, State: api.NetworkMemberState(m.State), Address: m.Address, InviteUntil: m.InviteUntil, ValidUntil: m.ValidUntil})
	}
	return out, nil
}

// ChangeVirtualNetwork accepts only the digest of a device-generated request.
func (h *apiHandler) ChangeVirtualNetwork(ctx context.Context, r api.ChangeVirtualNetworkRequestObject) (api.ChangeVirtualNetworkResponseObject, error) {
	a, err := h.meshActor(ctx, r.WorkspaceId)
	if err != nil {
		return nil, err
	}
	b := r.Body
	if b == nil {
		return nil, mesh.Invalid()
	}
	var policy *mesh.RelayPolicy
	if b.Policy != nil {
		policy = &mesh.RelayPolicy{Mbps: b.Policy.Mbps, QuotaMiB: b.Policy.QuotaMiB, Period: string(b.Policy.Period)}
	}
	key, err := h.mesh.Change(ctx, a, mesh.Change{Policy: policy, AllowTun: b.AllowTun, Action: string(b.Action), Name: b.Name, NetworkID: b.NetworkId, CIDR: b.Cidr, MemberID: b.MemberId, RequestCode: b.RequestCode, Hours: b.Hours, RelayID: b.RelayId, Binding: b.Binding, Version: b.Version})
	if err != nil {
		return nil, err
	}
	return api.ChangeVirtualNetwork200JSONResponse{Id: key}, nil
}

// EnrollVirtualNetwork requires proof from the requesting device even for a signed-in owner.
func (h *apiHandler) EnrollVirtualNetwork(ctx context.Context, r api.EnrollVirtualNetworkRequestObject) (api.EnrollVirtualNetworkResponseObject, error) {
	if ctx.Value(secureDeviceRequest{}) != true {
		return nil, insecureDevice()
	}
	ws, err := id.ParseWorkspace(r.WorkspaceId)
	header, _ := ctx.Value(meshBearer{}).(string)
	proof, ok := strings.CutPrefix(header, "Bearer ")
	if err != nil || !ok || r.Body == nil || h.mesh == nil || len(proof) != 43 {
		return nil, mesh.Denied()
	}
	d, err := h.mesh.Enroll(ctx, ws, r.Body.MemberId, proof, string(r.Body.Action))
	if err != nil {
		return nil, err
	}
	relays := make([]api.RelayPeer, 0, len(d.Relays))
	for _, r := range d.Relays {
		relays = append(relays, api.RelayPeer{Id: r.ID, Peer: r.Peer})
	}
	return api.EnrollVirtualNetwork200JSONResponse{StunServers: d.STUNServers, AllowTun: d.AllowTun, Relays: relays, InstanceId: d.InstanceID, Label: d.Label, Network: d.Network, Peer: d.Peer, Address: d.Address, Destination: d.Destination, Credential: d.Credential, ValidUntil: d.ValidUntil, State: d.State}, nil
}
