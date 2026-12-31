//go:build darwin || windows

package meshspec

import (
	"net"
	"net/netip"
	"runtime"
	"strconv"
	"strings"
)

// InterfaceCheck remembers existing interfaces so the helper can recognize a new adapter.
type InterfaceCheck struct {
	name     string
	prefix   netip.Prefix
	previous map[int]string
}

// InspectInterfaces checks the local routing table without reserving any resources.
func InspectInterfaces(g Grant) (InterfaceCheck, TunnelStatus) {
	prefix, ok := g.TunnelPrefix()
	c := InterfaceCheck{prefix: prefix, name: g.InterfaceName(), previous: map[int]string{}}
	if !ok {
		return c, TunnelDenied
	}
	if status := checkRoutes(prefix, 0); status != TunnelReady {
		return c, status
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return c, TunnelUnknownRoutes
	}
	for _, iface := range interfaces {
		if strings.EqualFold(iface.Name, c.name) {
			return c, TunnelConflict
		}
		c.previous[iface.Index] = iface.Name
		addrs, err := iface.Addrs()
		if err != nil {
			return c, TunnelUnknownRoutes
		}
		for _, addr := range addrs {
			if p, err := netip.ParsePrefix(addr.String()); err == nil && p.Overlaps(prefix) {
				return c, TunnelConflict
			}
		}
	}
	return c, TunnelReady
}

func (c InterfaceCheck) candidate(iface net.Interface) bool {
	if iface.Flags&net.FlagUp == 0 || c.previous[iface.Index] == iface.Name {
		return false
	}
	if runtime.GOOS == "windows" {
		return iface.Name == c.name
	}
	n, err := strconv.Atoi(strings.TrimPrefix(iface.Name, "utun"))
	return strings.HasPrefix(iface.Name, "utun") && err == nil && n >= 0 && iface.Flags&net.FlagPointToPoint != 0
}

// Ready requires the new adapter to own the expected address and route.
func (c InterfaceCheck) Ready() string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range interfaces {
		if !c.candidate(iface) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			// A macOS utun can report a /32 local address. Require the real /24 route on that same interface.
			p, err := netip.ParsePrefix(addr.String())
			if err == nil && p.Addr() == c.prefix.Addr() && checkRoutes(c.prefix, iface.Index) == TunnelReady {
				return iface.Name
			}
		}
	}
	return ""
}

type routeGuard struct {
	prefix netip.Prefix
	index  int
	found  bool
}

func (r *routeGuard) accept(dst netip.Prefix, index int) bool {
	if !dst.IsValid() {
		return false
	}
	if dst.Bits() == 0 || !dst.Overlaps(r.prefix) {
		return true
	}
	if r.index == 0 || index != r.index {
		return false
	}
	if dst.Masked() == r.prefix.Masked() {
		r.found = true
	}
	return true
}
