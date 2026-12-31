//go:build darwin || windows

package hostagent

import (
	"context"
	"time"

	"solomast/internal/platform/meshspec"
)

const tunSupported = true

func canCreateTun(g meshGrant) bool {
	_, ok := meshspec.Grant(g).TunnelPrefix()
	return ok
}

func (s *LocalControlServer) checkSystemTunnel(ctx context.Context, g meshGrant, p2p bool) meshspec.TunnelStatus {
	// Diagnose local VPN overlap even before the privileged helper is installed.
	if _, status := meshspec.InspectInterfaces(meshspec.Grant(g)); status != meshspec.TunnelReady {
		return status
	}
	dial, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	conn, err := dialMeshHelper(dial)
	if err != nil {
		return meshspec.TunnelNoHelper
	}
	return checkTunnelLease(conn, g, p2p)
}
