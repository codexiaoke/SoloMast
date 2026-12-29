// Package execution defines the unified Runtime interface implemented by
// native, Docker container, and (later) KVM/Virtualization strong-isolation backends.
package execution

import "context"

// IsolationLevel identifies the required execution isolation guarantee.
type IsolationLevel string

const (
	// IsolationNative runs directly under a restricted OS user account (trusted projects only).
	IsolationNative IsolationLevel = "native"
	// IsolationContainer runs inside a non-privileged container (Docker/Podman).
	IsolationContainer IsolationLevel = "container"
	// IsolationStrong runs inside an independent kernel sandbox (Firecracker/Kata/Virtualization).
	IsolationStrong IsolationLevel = "strong"
)

// Capabilities describes what isolation modes and resource limits a host can genuinely enforce.
type Capabilities struct {
	SupportedLevels    []IsolationLevel
	EnforcedLimits     []string
	MonitoredOnly      []string
	UnsupportedReasons map[IsolationLevel]string
}

// Spec fixes the immutable execution parameters approved for a single operation.
type Spec struct {
	OperationID string
	Level       IsolationLevel
	WorkDir     string
	Command     []string
}

// Status reports the observed execution state of a prepared or running task.
type Status struct {
	OperationID string
	State       string
	ExitCode    int
}

// Runtime is implemented by each host execution backend (native, Docker, KVM).
type Runtime interface {
	Capabilities(ctx context.Context) (Capabilities, error)
	Prepare(ctx context.Context, spec Spec) error
	Start(ctx context.Context, operationID string) error
	Status(ctx context.Context, operationID string) (Status, error)
	Stop(ctx context.Context, operationID string) error
	Cleanup(ctx context.Context, operationID string) error
}
