package hostagent

import (
	"context"
	"net/http"
	"time"

	"solomast/internal/platform/meshspec"
)

func (s *LocalControlServer) handleCheckTunnel(w http.ResponseWriter, r *http.Request) {
	var options struct {
		P2P bool `json:"p2p"`
	}
	if !readNetworkOptions(w, r, &options) {
		return
	}
	status := s.checkTunnel(r.Context(), r.PathValue("id"), options.P2P)
	writeLocalJSON(w, http.StatusOK, map[string]meshspec.TunnelStatus{"status": status})
}

func (s *LocalControlServer) checkTunnel(ctx context.Context, instance string, p2p bool) meshspec.TunnelStatus {
	s.mu.Lock()
	panel, epoch := s.panelURL, s.grantEpoch
	disabled := s.hostRole == HostRoleClientOnly || s.closed
	s.mu.Unlock()
	if disabled {
		return meshspec.TunnelDisabled
	}
	g, ok := s.networkProfile(instance, panel)
	if !ok {
		return meshspec.TunnelInvalid
	}
	if !time.Now().Before(g.ValidUntil) {
		return meshspec.TunnelExpired
	}
	if _, ok := meshspec.Grant(g).TunnelPrefix(); !g.AllowTun || !ok {
		return meshspec.TunnelDenied
	}
	if p2p && len(g.STUNServers) == 0 {
		return meshspec.TunnelNoSTUN
	}
	share := g.share()
	share.tun = true
	share.LocalTarget = meshspec.Grant(g).InterfaceName()
	if status := s.checkTunnelSlot(share, epoch); status != meshspec.TunnelReady {
		return status
	}
	status := s.checkSystemTunnel(ctx, g, p2p)
	// A concurrent connection or panel change can invalidate a slow helper response.
	if current := s.checkTunnelSlot(share, epoch); current != meshspec.TunnelReady {
		return current
	}
	if !time.Now().Before(g.ValidUntil) {
		return meshspec.TunnelExpired
	}
	return status
}

func (s *LocalControlServer) checkTunnelSlot(share LocalShare, epoch uint64) meshspec.TunnelStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if epoch != s.grantEpoch || s.closed || s.hostRole == HostRoleClientOnly {
		return meshspec.TunnelDisabled
	}
	if s.shareConflictLocked(share) != nil {
		return meshspec.TunnelBusy
	}
	return meshspec.TunnelReady
}
