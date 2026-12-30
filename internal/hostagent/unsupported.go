//go:build !linux

package hostagent

import (
	"context"
	"errors"

	proto "solomast/internal/platform/deviceproto"
)

type sampler struct{}

func (*sampler) collect() proto.Snapshot { return proto.Snapshot{Paused: true} }
func perform(context.Context, proto.Frame, *proto.Frame, PolicySnapshot) error {
	return errors.New("unsupported platform")
}
