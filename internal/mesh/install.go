package mesh

import (
	"context"

	"solomast/internal/devices"
	"solomast/internal/platform/apperr"
	proto "solomast/internal/platform/deviceproto"
)

// RelayFleet limits installation to the authenticated connection for the configured device.
type RelayFleet interface {
	List(context.Context, string) ([]devices.Host, error)
	Operate(context.Context, devices.Key, proto.Frame) (proto.Frame, error)
}

func (s *Service) installRelay(ctx context.Context, a Actor, n Network, r Relay, version int) (string, error) {
	if r.Node == "" || r.DeviceID == "" || s.Fleet == nil {
		return "", Conflict()
	}
	ws := a.Workspace.String()
	hosts, err := s.Fleet.List(ctx, ws)
	if err != nil {
		return "", err
	}
	for _, h := range hosts {
		if h.ID != r.DeviceID {
			continue
		}
		snap := h.Snapshot
		if !h.Online || snap.Paused || !snap.Apps || !snap.RootAccess || snap.HostingMode != "full" || !snap.RelayInstall {
			break
		}
		// Recheck current ownership and the reviewed slot before leaving the database boundary.
		if err := s.Store.AuthorizeInstall(ctx, a, n, r, version); err != nil {
			return "", err
		}
		result, err := s.Fleet.Operate(ctx, devices.Key{Workspace: ws, ID: h.ID}, proto.Frame{
			Action: "relay", Destination: "install", RootAccess: true, Target: r.Node, Content: ws, Payload: h.ID,
		})
		if err != nil {
			return "", err
		}
		if result.Content != "active" {
			return "", apperr.Conflict("MESH_INSTALL", "Relay installation was not confirmed.")
		}
		return r.Node, nil
	}
	return "", apperr.Conflict("MESH_HOST", "The approved Linux device is offline or not authorized to install services.")
}
