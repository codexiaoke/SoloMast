// Package events defines the unified domain event envelope and publisher
// contract shared across SoloMast modules.
package events

import (
	"context"
	"time"

	"solomast/internal/platform/id"
)

// Envelope represents a versioned domain event emitted after a state change.
type Envelope struct {
	ID          string
	Type        string
	Version     int
	Source      string
	WorkspaceID id.WorkspaceID
	OperationID id.OperationID
	OccurredAt  time.Time
	Payload     any
}

// Publisher dispatches domain events for in-process observers or durable delivery.
type Publisher interface {
	Publish(ctx context.Context, ev Envelope) error
}

// NopPublisher discards events; useful in unit tests and M0 bootstrap.
type NopPublisher struct{}

// Publish satisfies Publisher without side effects.
func (NopPublisher) Publish(context.Context, Envelope) error { return nil }
