package system

import (
	"errors"

	"solomast/internal/platform/clock"
)

// Service coordinates unified timeline recording, background task lifecycle,
// transactional job enqueueing, and real-time progress fan-out.
type Service struct {
	store    Store
	access   AccessChecker
	clock    clock.Clock
	canceler JobCanceler
	events   EventSink
}

// Option customizes optional dependencies on Service.
type Option func(*Service)

// WithJobCanceler wires a River job canceler so running task cancellations stop active workers.
func WithJobCanceler(c JobCanceler) Option {
	return func(s *Service) { s.canceler = c }
}

// WithEventSink wires a real-time SSE event sink for live task progress updates.
func WithEventSink(sink EventSink) Option {
	return func(s *Service) { s.events = sink }
}

// New constructs a system Service with explicit dependencies.
func New(store Store, access AccessChecker, clk clock.Clock, opts ...Option) (*Service, error) {
	if store == nil {
		return nil, errors.New("system store is required")
	}
	if access == nil {
		return nil, errors.New("system access checker is required")
	}
	if clk == nil {
		clk = clock.Real()
	}
	svc := &Service{
		store:  store,
		access: access,
		clock:  clk,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(svc)
		}
	}
	return svc, nil
}
