package hostagent

import (
	"context"
	"net"

	"github.com/Microsoft/go-winio"

	"solomast/internal/platform/meshspec"
)

func dialMeshHelper(ctx context.Context) (net.Conn, error) {
	return winio.DialPipeContext(ctx, meshspec.TunnelSocket)
}
