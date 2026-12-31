package hostagent

import (
	"context"
	"net"

	"solomast/internal/platform/meshspec"
)

func dialMeshHelper(ctx context.Context) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "unix", meshspec.TunnelSocket)
}
