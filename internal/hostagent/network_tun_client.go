package hostagent

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"time"

	"solomast/internal/platform/meshspec"
)

func (s *LocalControlServer) runDesktopTunnel(ctx context.Context, g meshGrant, p2p bool, ready chan<- struct{}) {
	dial, cancel := context.WithTimeout(ctx, 2*time.Second)
	conn, err := dialMeshHelper(dial)
	cancel()
	if err != nil {
		return
	}
	s.leaseTunnel(ctx, conn, g, p2p, ready)
}

func (s *LocalControlServer) leaseTunnel(ctx context.Context, conn net.Conn, g meshGrant, p2p bool, ready chan<- struct{}) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if json.NewEncoder(conn).Encode(meshspec.Grant(g).Request(p2p)) != nil {
		return
	}
	// A live connection leases the interface. Wait for EOF on normal stop so the helper can reap the core first.
	stop := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		_, _ = conn.Write([]byte{1})
	})
	defer stop()
	var name string
	if json.NewDecoder(io.LimitReader(conn, 256)).Decode(&name) != nil || !hasAddress(name, g.Address) {
		return
	}
	_ = conn.SetDeadline(time.Time{})
	if ctx.Err() != nil {
		return
	}
	s.mu.Lock()
	current, ok := s.shares[g.InstanceID]
	if ok && current.tun && ctx.Err() == nil {
		current.LocalTarget = name
		s.shares[g.InstanceID] = current
	}
	s.mu.Unlock()
	if !ok || !current.tun || ctx.Err() != nil {
		return
	}
	ready <- struct{}{}
	var end [1]byte
	_, _ = conn.Read(end[:])
}

func hasAddress(name, address string) bool {
	iface, err := net.InterfaceByName(name)
	if err != nil || iface.Flags&net.FlagUp == 0 {
		return false
	}
	target, err := netip.ParsePrefix(address)
	if err != nil {
		return false
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr() == target.Addr() {
			return true
		}
	}
	return false
}

func checkTunnelLease(conn net.Conn, g meshGrant, p2p bool) meshspec.TunnelStatus {
	defer func() { _ = conn.Close() }()
	if conn.SetDeadline(time.Now().Add(2*time.Second)) != nil {
		return meshspec.TunnelRejected
	}
	request := meshspec.TunnelCheck{Check: meshspec.Grant(g).Request(p2p)}
	var status meshspec.TunnelStatus
	if json.NewEncoder(conn).Encode(request) != nil || json.NewDecoder(io.LimitReader(conn, 128)).Decode(&status) != nil || status.Hint() == "" {
		return meshspec.TunnelRejected
	}
	return status
}
