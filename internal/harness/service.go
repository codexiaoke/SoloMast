package harness

import (
	"errors"

	"solomast/internal/platform/clock"
)

// Service orchestrates AI model profile management, manual model selection checks,
// monthly budget enforcement, and token/cost accounting.
type Service struct {
	store   Store
	access  AccessChecker
	secrets SecretAuthorizer
	clock   clock.Clock
}

// New constructs a harness Service with explicit dependencies.
func New(store Store, access AccessChecker, secrets SecretAuthorizer, clk clock.Clock) (*Service, error) {
	if store == nil {
		return nil, errors.New("harness store is required")
	}
	if access == nil {
		return nil, errors.New("harness access checker is required")
	}
	if secrets == nil {
		return nil, errors.New("harness secret authorizer is required")
	}
	if clk == nil {
		clk = clock.Real()
	}
	return &Service{
		store:   store,
		access:  access,
		secrets: secrets,
		clock:   clk,
	}, nil
}
