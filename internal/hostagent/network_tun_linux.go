package hostagent

import (
	"net"
	"net/netip"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

const tunSupported = true

func canCreateTun(g meshGrant) bool {
	prefix, err := netip.ParsePrefix(g.Address)
	if err != nil || !prefix.Addr().Is4() || !prefix.Addr().IsPrivate() || prefix.Bits() != 24 || prefix.Addr().As4()[3] == 0 || prefix.Addr().As4()[3] == 255 {
		return false
	}
	if info, err := os.Stat("/dev/net/tun"); err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, iface := range interfaces {
		if iface.Name == g.interfaceName() {
			return false
		}
		addrs, err := iface.Addrs()
		if err != nil {
			return false
		}
		for _, a := range addrs {
			if sameSubnet(g.Address, a.String()) {
				return false
			}
		}
	}
	// Include policy tables and static routes, even on interfaces without a local address.
	raw, err := syscall.NetlinkRIB(syscall.RTM_GETROUTE, syscall.AF_INET)
	if err != nil {
		return false
	}
	messages, err := syscall.ParseNetlinkMessage(raw)
	if err != nil {
		return false
	}
	for _, m := range messages {
		if m.Header.Flags&unix.NLM_F_DUMP_INTR != 0 || m.Header.Type == syscall.NLMSG_ERROR {
			return false
		}
		if m.Header.Type != syscall.RTM_NEWROUTE {
			continue
		}
		if len(m.Data) < syscall.SizeofRtMsg {
			return false
		}
		bits := int(m.Data[1])
		if bits == 0 {
			continue
		}
		attrs, err := syscall.ParseNetlinkRouteAttr(&m)
		if err != nil {
			return false
		}
		for _, a := range attrs {
			if a.Attr.Type != syscall.RTA_DST {
				continue
			}
			ip, ok := netip.AddrFromSlice(a.Value)
			if !ok || !ip.Is4() || bits > 32 || prefix.Overlaps(netip.PrefixFrom(ip, bits)) {
				return false
			}
		}
	}
	return true
}
