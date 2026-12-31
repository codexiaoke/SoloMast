//go:build !darwin && !windows

package hostagent

import (
	"context"
	"errors"
	"net"
)

func dialMeshHelper(context.Context) (net.Conn, error) { return nil, errors.ErrUnsupported }
