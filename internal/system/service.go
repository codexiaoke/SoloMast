package system

import (
	"errors"

	"solomast/internal/platform/clock"
)

// Service coordinates unified timeline recording and authorized timeline queries.
type Service struct {
	store  Store
	access AccessChecker
	clock  clock.Clock
}

// New constructs a system Service with explicit dependencies.
func New(store Store, access AccessChecker, clk clock.Clock) (*Service, error) {
	if store == nil {
		return nil, errors.New("system store is required")
	}
	if access == nil {
		return nil, errors.New("system access checker is required")
	}
	if clk == nil {
		clk = clock.Real()
	}
	return &Service{
		store:  store,
		access: access,
		clock:  clk,
	}, nil
}
