//go:build !linux && !darwin && !windows

package hostagent

import (
	"context"

	"solomast/internal/platform/meshspec"
)

const tunSupported = false

func canCreateTun(meshGrant) bool { return false }

func (s *LocalControlServer) checkSystemTunnel(context.Context, meshGrant, bool) meshspec.TunnelStatus {
	return meshspec.TunnelUnsupported
}
