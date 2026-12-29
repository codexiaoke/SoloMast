// Package helper implements the independent local privileged executor
// (solomast-helper). It listens only on a restricted local IPC channel,
// verifies caller OS identity, and executes strictly allowlisted actions.
package helper

import (
	"context"
	"errors"
	"log/slog"
)

// ErrActionNotAllowed is returned when a requested action is absent from the local allowlist.
var ErrActionNotAllowed = errors.New("privileged action is not allowlisted")

// ActionRequest represents a single verified privileged operation request.
type ActionRequest struct {
	OperationID string
	Action      string
	Target      string
}

// Policy defines the immutable read-only set of actions permitted on this host.
type Policy struct {
	AllowedActions map[string]struct{}
}

// Allows reports whether action is explicitly permitted by the local allowlist.
func (p Policy) Allows(action string) bool {
	_, ok := p.AllowedActions[action]
	return ok
}

// Server serves local restricted IPC requests until ctx is canceled.
type Server struct {
	logger *slog.Logger
	policy Policy
}

// NewServer constructs a solomast-helper Server with an explicit read-only policy.
func NewServer(logger *slog.Logger, policy Policy) *Server {
	return &Server{logger: logger, policy: policy}
}

// Run blocks until ctx is canceled; OS-specific socket/pipe listeners land in M3.
func (s *Server) Run(ctx context.Context) error {
	s.logger.Info("solomast-helper ready", "allowlisted_actions", len(s.policy.AllowedActions))
	<-ctx.Done()
	return nil
}
