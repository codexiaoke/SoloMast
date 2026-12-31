// Package hostagent implements the unprivileged Go device background service
// (mTLS connection, immutable local policy snapshots, tunnels, and execution).
// It intentionally has zero dependency on the panel PostgreSQL database.
package hostagent

import "sync/atomic"

// HostingMode defines how much of the host is exposed to the paired panel.
type HostingMode string

const (
	// HostingModeFull allows full panel management within local safety switches.
	HostingModeFull HostingMode = "full"
	// HostingModeRestricted limits panel actions to explicitly approved paths and services.
	HostingModeRestricted HostingMode = "restricted"
)

// PrivilegeMode defines whether and how solomast-helper may be invoked.
type PrivilegeMode string

const (
	// PrivilegeNone forbids any privileged elevation and never starts solomast-helper.
	PrivilegeNone PrivilegeMode = "none"
	// PrivilegeOnDemand requests a single-shot local OS prompt per privileged action.
	PrivilegeOnDemand PrivilegeMode = "on_demand"
	// PrivilegePersistent delegates allowlisted actions to an installed local helper service.
	PrivilegePersistent PrivilegeMode = "persistent"
)

// PolicySnapshot is an immutable local authorization snapshot swapped atomically
// so active operations observe a consistent policy without lock contention.
type PolicySnapshot struct {
	HostingMode    HostingMode
	PrivilegeMode  PrivilegeMode
	RemotePaused   bool
	AllowTerminal  bool
	AllowApps      bool
	RootAccess     bool
	AllowedPaths   []string
	restrictedRoot string
	MaxCPUPercent  int
	MaxMemoryMB    int
}

// PolicyStore holds the active PolicySnapshot atomically.
type PolicyStore struct {
	current atomic.Pointer[PolicySnapshot]
}

// NewPolicyStore initializes a PolicyStore with a safe restricted, unprivileged default.
func NewPolicyStore(initial PolicySnapshot) *PolicyStore {
	ps := &PolicyStore{}
	snap := initial
	ps.current.Store(&snap)
	return ps
}

// Load returns the current immutable PolicySnapshot.
func (p *PolicyStore) Load() PolicySnapshot {
	snap := p.current.Load()
	if snap == nil {
		return PolicySnapshot{
			HostingMode:   HostingModeRestricted,
			PrivilegeMode: PrivilegeNone,
		}
	}
	return *snap
}

// Swap atomically replaces the active PolicySnapshot.
func (p *PolicyStore) Swap(next PolicySnapshot) {
	snap := next
	p.current.Store(&snap)
}

func (p PolicySnapshot) administrative() bool {
	return p.RootAccess && p.HostingMode == HostingModeFull && p.PrivilegeMode == PrivilegePersistent
}
