package meshspec

// TunnelCheck wraps the entire request so older helpers never see a valid lease.
type TunnelCheck struct {
	Check TunnelRequest
}

// TunnelStatus is the only information returned by a preflight check.
type TunnelStatus string

// Preflight outcomes describe one local blocker without exposing routes or secrets.
const (
	TunnelReady         TunnelStatus = "ready"
	TunnelDisabled      TunnelStatus = "disabled"
	TunnelInvalid       TunnelStatus = "invalidGrant"
	TunnelExpired       TunnelStatus = "expired"
	TunnelDenied        TunnelStatus = "notApproved"
	TunnelNoSTUN        TunnelStatus = "noStun"
	TunnelBusy          TunnelStatus = "busy"
	TunnelConflict      TunnelStatus = "routeConflict"
	TunnelUnknownRoutes TunnelStatus = "routesUnavailable"
	TunnelNoCore        TunnelStatus = "coreMissing"
	TunnelNoDevice      TunnelStatus = "tunMissing"
	TunnelNoPrivilege   TunnelStatus = "permissionDenied"
	TunnelNoHelper      TunnelStatus = "helperOffline"
	TunnelRejected      TunnelStatus = "helperRejected"
	TunnelNoApproval    TunnelStatus = "localApprovalMissing"
	TunnelUnsupported   TunnelStatus = "unsupported"
)

// Hint returns only known outcomes. Never pass through arbitrary text from another process.
func (s TunnelStatus) Hint() string {
	switch s {
	case TunnelReady:
		return "Local checks passed. No adapter was created and peers were not probed."
	case TunnelDisabled:
		return "Enable the local development channel or edge mode first."
	case TunnelInvalid:
		return "Check the network grant for this instance and panel."
	case TunnelExpired:
		return "Request a new network grant."
	case TunnelDenied:
		return "Request virtual interface approval for a private /24 network."
	case TunnelNoSTUN:
		return "No STUN servers were approved. Omit --p2p or renew the grant."
	case TunnelBusy:
		return "The instance or network is already in use."
	case TunnelConflict:
		return "An interface or route overlaps this network. Check VPN routes or use another subnet."
	case TunnelUnknownRoutes:
		return "Unable to read local interfaces or the routing table."
	case TunnelNoCore:
		return "Check the installed EasyTier executable."
	case TunnelNoDevice:
		return "Check the system tunnel device or driver installation."
	case TunnelNoPrivilege:
		return "Check device access and NET_ADMIN privileges."
	case TunnelNoHelper:
		return "Check that the local mesh helper is installed and running."
	case TunnelRejected:
		return "Check the helper version, approved account and device executable."
	case TunnelNoApproval:
		return "Ask the local administrator to verify the installed copy of the network grant."
	case TunnelUnsupported:
		return "Virtual interfaces are unavailable on this platform."
	}
	return ""
}
