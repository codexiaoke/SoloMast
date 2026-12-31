package devices

import (
	"context"
	"time"

	"solomast/internal/platform/apperr"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
)

// Reading omits unavailable dimensions instead of treating missing counters as zero.
type Reading struct {
	CPU, Memory, Disk, Swap *float64
	Rx, Tx, Read, Write     *float64
	Load1, Load5, Load15    *float64
}

// Point preserves spikes even when long windows combine multiple observations.
type Point struct {
	At                        time.Time
	Samples                   int
	Gap                       bool
	Average, Minimum, Maximum Reading
}

// History uses a panel-based window even when the device clock is inaccurate.
type History struct {
	Start, End time.Time
	Step       int
	Points     []Point
}

// Metrics bounds response size and never opens a device session to read history.
func (s *Service) Metrics(ctx context.Context, k Key, window string) (History, error) {
	if _, err := id.ParseDevice(k.ID); err != nil {
		return History{}, apperr.InvalidArgument("INVALID_DEVICE", "Invalid device.")
	}
	var span time.Duration
	var step int
	switch window {
	case "15m":
		span, step = 15*time.Minute, 5
	case "1h":
		span, step = time.Hour, 15
	case "6h":
		span, step = 6*time.Hour, 60
	case "24h":
		span, step = 24*time.Hour, 300
	case "7d":
		span, step = 7*24*time.Hour, 1800
	default:
		return History{}, apperr.InvalidArgument("INVALID_METRIC_WINDOW", "Unsupported time range.")
	}
	return s.Store.Metrics(ctx, k, span, step)
}

// Measurement accepts only the current snapshot. The overlapping device history uses a different clock.
func Measurement(s proto.Snapshot) Reading {
	var v Reading
	if s.Memory > 0 {
		v.Memory = used(s.Memory, s.Available)
		if s.CPU >= 0 && s.CPU <= 100 {
			v.CPU = &s.CPU
			if s.Rx >= 0 && s.Tx >= 0 {
				v.Rx, v.Tx = new(float64(s.Rx)), new(float64(s.Tx))
			}
		}
	}
	v.Disk = used(s.Disk, s.Free)
	v.Swap = used(s.Swap, s.SwapFree)
	if s.IO != nil && s.IO[0] >= 0 && s.IO[1] >= 0 {
		v.Read, v.Write = new(float64(s.IO[0])), new(float64(s.IO[1]))
	}
	if l := s.Load; l != nil && l[0] >= 0 && l[1] >= 0 && l[2] >= 0 {
		v.Load1, v.Load5, v.Load15 = &l[0], &l[1], &l[2]
	}
	return v
}

func used(total, free int64) *float64 {
	if total <= 0 || free < 0 || free > total {
		return nil
	}
	return new(100 * float64(total-free) / float64(total))
}
