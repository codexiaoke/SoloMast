package hostagent

import (
	"context"
	"net"
	"net/netip"
	"os"
	"syscall"

	"golang.org/x/sys/unix"

	"solomast/internal/platform/meshspec"
)

const tunSupported = true

func (s *LocalControlServer) checkSystemTunnel(_ context.Context, g meshGrant, _ bool) meshspec.TunnelStatus {
	if status := inspectLinuxTunnel(g); status != meshspec.TunnelReady {
		return status
	}
	if info, err := os.Stat(s.meshPath); err != nil || !info.Mode().IsRegular() || unix.Access(s.meshPath, unix.X_OK) != nil {
		return meshspec.TunnelNoCore
	}
	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var caps [2]unix.CapUserData
	if unix.Access("/dev/net/tun", unix.R_OK|unix.W_OK) != nil || unix.Capget(&header, &caps[0]) != nil || caps[0].Effective&(1<<unix.CAP_NET_ADMIN) == 0 {
		return meshspec.TunnelNoPrivilege
	}
	return meshspec.TunnelReady
}

func canCreateTun(g meshGrant) bool {
	return inspectLinuxTunnel(g) == meshspec.TunnelReady
}

func inspectLinuxTunnel(g meshGrant) meshspec.TunnelStatus {
	prefix, ok := meshspec.Grant(g).TunnelPrefix()
	if !ok {
		return meshspec.TunnelDenied
	}
	if info, err := os.Stat("/dev/net/tun"); err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return meshspec.TunnelNoDevice
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return meshspec.TunnelUnknownRoutes
	}
	for _, iface := range interfaces {
		if iface.Name == meshspec.Grant(g).InterfaceName() {
			return meshspec.TunnelConflict
		}
		addrs, err := iface.Addrs()
		if err != nil {
			return meshspec.TunnelUnknownRoutes
		}
		for _, a := range addrs {
			if sameSubnet(g.Address, a.String()) {
				return meshspec.TunnelConflict
			}
		}
	}
	// Include policy tables and static routes, even on interfaces without a local address.
	raw, err := syscall.NetlinkRIB(syscall.RTM_GETROUTE, syscall.AF_INET)
	if err != nil {
		return meshspec.TunnelUnknownRoutes
	}
	messages, err := syscall.ParseNetlinkMessage(raw)
	if err != nil {
		return meshspec.TunnelUnknownRoutes
	}
	for _, m := range messages {
		if m.Header.Flags&unix.NLM_F_DUMP_INTR != 0 || m.Header.Type == syscall.NLMSG_ERROR {
			return meshspec.TunnelUnknownRoutes
		}
		if m.Header.Type != syscall.RTM_NEWROUTE {
			continue
		}
		if len(m.Data) < syscall.SizeofRtMsg {
			return meshspec.TunnelUnknownRoutes
		}
		bits := int(m.Data[1])
		if bits == 0 {
			continue
		}
		attrs, err := syscall.ParseNetlinkRouteAttr(&m)
		if err != nil {
			return meshspec.TunnelUnknownRoutes
		}
		for _, a := range attrs {
			if a.Attr.Type != syscall.RTA_DST {
				continue
			}
			ip, ok := netip.AddrFromSlice(a.Value)
			if !ok || !ip.Is4() || bits > 32 {
				return meshspec.TunnelUnknownRoutes
			}
			if prefix.Overlaps(netip.PrefixFrom(ip, bits)) {
				return meshspec.TunnelConflict
			}
		}
	}
	return meshspec.TunnelReady
}
