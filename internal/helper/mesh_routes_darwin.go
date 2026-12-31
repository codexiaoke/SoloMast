package helper

import (
	"net"
	"net/netip"
	"syscall"

	"golang.org/x/net/route"
)

func checkRoutes(prefix netip.Prefix, index int) bool {
	raw, err := route.FetchRIB(syscall.AF_INET, route.RIBTypeRoute, 0)
	if err != nil {
		return false
	}
	msgs, err := route.ParseRIB(route.RIBTypeRoute, raw)
	if err != nil {
		return false
	}
	guard := routeGuard{prefix: prefix, index: index}
	for _, msg := range msgs {
		m, ok := msg.(*route.RouteMessage)
		if !ok || len(m.Addrs) <= syscall.RTAX_NETMASK {
			continue
		}
		dst, ok := m.Addrs[syscall.RTAX_DST].(*route.Inet4Addr)
		if !ok {
			continue
		}
		bits := 32
		if m.Flags&syscall.RTF_HOST == 0 {
			mask, ok := m.Addrs[syscall.RTAX_NETMASK].(*route.Inet4Addr)
			if !ok {
				return false
			}
			size, total := net.IPMask(mask.IP[:]).Size()
			if total != 32 {
				return false
			}
			bits = size
		}
		ip := netip.AddrFrom4(dst.IP)
		// Darwin may install a host route for the new local address via lo0.
		if index != 0 && bits == 32 && ip == prefix.Addr() && m.Flags&syscall.RTF_LOCAL != 0 {
			continue
		}
		if !guard.accept(netip.PrefixFrom(ip, bits), m.Index) {
			return false
		}
	}
	return index == 0 || guard.found
}
