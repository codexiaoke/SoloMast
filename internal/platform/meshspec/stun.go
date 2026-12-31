// Package meshspec validates settings shared by the panel and local network agent.
package meshspec

import "net/netip"

// ValidSTUN restricts NAT discovery to explicit, unambiguous UDP endpoints.
func ValidSTUN(servers []string) bool {
	if len(servers) == 1 || len(servers) > 8 {
		return false
	}
	// EasyTier needs responses from at least two different socket addresses to classify NAT.
	seen := map[netip.AddrPort]bool{}
	for _, server := range servers {
		addr, err := netip.ParseAddrPort(server)
		if err != nil || !addr.Addr().Is4() || !addr.Addr().IsGlobalUnicast() || addr.Addr().As4()[0] == 0 || addr.Port() == 0 || addr.String() != server || seen[addr] {
			return false
		}
		seen[addr] = true
	}
	return true
}
