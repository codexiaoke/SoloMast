//go:build !linux && !darwin && !windows

package hostagent

const tunSupported = false

func canCreateTun(meshGrant) bool { return false }
