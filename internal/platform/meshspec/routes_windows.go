package meshspec

import (
	"net/netip"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

func checkRoutes(prefix netip.Prefix, index int) TunnelStatus {
	rows, err := winipcfg.GetIPForwardTable2(windows.AF_INET)
	if err != nil {
		return TunnelUnknownRoutes
	}
	guard := routeGuard{prefix: prefix, index: index}
	for _, r := range rows {
		if !guard.accept(r.DestinationPrefix.Prefix(), int(r.InterfaceIndex)) {
			return TunnelConflict
		}
	}
	if index != 0 && !guard.found {
		return TunnelUnknownRoutes
	}
	return TunnelReady
}
