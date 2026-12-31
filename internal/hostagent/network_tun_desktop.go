//go:build darwin || windows

package hostagent

import "solomast/internal/platform/meshspec"

const tunSupported = true

func canCreateTun(g meshGrant) bool {
	_, ok := meshspec.Grant(g).TunnelPrefix()
	return ok
}
