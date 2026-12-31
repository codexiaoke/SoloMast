//go:build !linux

package hostagent

const tunSupported = false

func canCreateTun(meshGrant) bool { return false }
