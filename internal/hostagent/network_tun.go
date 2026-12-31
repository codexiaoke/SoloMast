package hostagent

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"time"
)

func networkReadyState(tun bool) string {
	if tun {
		return "tun"
	}
	return "listening"
}

func sameSubnet(first, second string) bool {
	a, err := netip.ParsePrefix(first)
	b, e := netip.ParsePrefix(second)
	return err == nil && e == nil && a.Overlaps(b)
}

func (g meshGrant) interfaceName() string {
	return "sm" + strings.ReplaceAll(g.InstanceID, "-", "")[:12]
}

func (g meshGrant) interfaceReady() bool {
	iface, err := net.InterfaceByName(g.interfaceName())
	if err != nil || iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagPointToPoint == 0 {
		return false
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if a.String() == g.Address {
			return true
		}
	}
	return false
}

// The kernel can remove an interface while its owner is still running.
func monitorInterface(ctx context.Context, g meshGrant, done <-chan struct{}) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-tick.C:
			if !g.interfaceReady() {
				return
			}
		}
	}
}
