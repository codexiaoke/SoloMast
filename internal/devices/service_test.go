package devices

import (
	"errors"
	"testing"

	"solomast/internal/platform/apperr"
	proto "solomast/internal/platform/deviceproto"
)

func TestOperationResult(t *testing.T) {
	for _, tc := range []struct {
		reply string
		code  string
	}{
		{"busy", "DEVICE_BUSY"},
		{"rejected", "DEVICE_REFUSED"},
		{"unexpected error", "DEVICE_REFUSED"},
	} {
		t.Run(tc.reply, func(t *testing.T) {
			_, err := operationResult(proto.Frame{Kind: "result", Error: tc.reply}, nil)
			var problem *apperr.Error
			if !errors.As(err, &problem) || problem.Code != tc.code || problem.HTTPStatus() != 409 {
				t.Fatalf("expected conflict %s, got %v", tc.code, err)
			}
		})
	}
}
