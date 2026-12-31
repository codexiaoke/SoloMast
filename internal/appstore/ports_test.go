package appstore

import (
	"context"
	"testing"

	"solomast/internal/devices"
	proto "solomast/internal/platform/deviceproto"
)

type listeningFleet struct {
	Fleet
	listener string
}

func (f listeningFleet) Operate(context.Context, devices.Key, proto.Frame) (proto.Frame, error) {
	return proto.Frame{Rows: []proto.Row{{Name: f.listener, Value: "TCP"}}}, nil
}

func TestRebindOwnPort(t *testing.T) {
	for _, tc := range []struct {
		listener, old, next string
		block               bool
	}{
		{"127.0.0.1:6380", "127.0.0.1:6380:6379", "0.0.0.0:6380:6379/tcp", false},
		{"0.0.0.0:6380", "6380:6379", "127.0.0.1:6380:6379", false},
		{"192.168.1.3:6380", "127.0.0.1:6380:6379", "0.0.0.0:6380:6379", true},
		{"127.0.0.1:6380", "127.0.0.1:6380:6379/udp", "0.0.0.0:6380:6379", true},
		{"127.0.0.1:6380", "127.0.0.1:6379:6379", "0.0.0.0:6380:6379", true},
	} {
		s := Service{Fleet: listeningFleet{listener: tc.listener}}
		err := s.checkPorts(t.Context(), devices.Key{}, []string{tc.old}, []string{tc.next})
		if (err != nil) != tc.block {
			t.Errorf("%s to %s with %s: %v", tc.old, tc.next, tc.listener, err)
		}
	}
}
