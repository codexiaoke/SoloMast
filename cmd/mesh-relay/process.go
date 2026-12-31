package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/pelletier/go-toml/v2"

	"solomast/internal/mesh"
)

type relayProcess struct {
	meter            *nodeMeter
	closeBudget      func()
	ctx              context.Context
	issuer           mesh.Issuer
	slot             mesh.Relay
	core, secretFile string
	cmd              *exec.Cmd
	done             chan struct{}
	dir              string
	retry            time.Time
}

func (p *relayProcess) config() ([]byte, error) {
	f, err := os.Open(p.secretFile) //nolint:gosec // G304: The service unit supplies a dedicated secret file outside the API.
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("expected a private relay secret")
	}
	data, err := io.ReadAll(io.LimitReader(f, 1025))
	secret := strings.TrimRight(string(data), "\r\n")
	if err != nil || len(data) > 1024 || len(secret) < 16 || strings.IndexFunc(secret, unicode.IsControl) >= 0 {
		return nil, errors.New("invalid relay secret")
	}
	upstream := p.slot.Upstream
	if upstream == "" {
		upstream = p.issuer.Peer
	}
	// Private network membership and an empty foreign whitelist prevent public relay service.
	return toml.Marshal(map[string]any{
		"instance_id": uuid.NewString(), "hostname": "sm-" + p.slot.ID, "instance_name": "sm-" + p.slot.ID,
		"listeners": []string{"tcp://" + p.slot.Listen}, "peer": []map[string]string{{"uri": upstream}},
		"stun_servers": []string{}, "tcp_stun_servers": []string{}, "stun_servers_v6": []string{},
		"network_identity": map[string]string{"network_name": p.issuer.Network, "network_secret": secret},
		"secure_mode":      map[string]bool{"enabled": true},
		"tcp_whitelist":    []string{"0"}, "udp_whitelist": []string{"0"},
		"flags": map[string]any{"no_tun": true, "bind_device": false, "private_mode": true, "relay_network_whitelist": "", "disable_upnp": true, "enable_ipv6": false, "disable_p2p": true, "disable_udp_hole_punching": true, "disable_tcp_hole_punching": true, "disable_relay_data": false},
	})
}

func (p *relayProcess) stop() {
	if p.cmd != nil {
		_ = p.cmd.Process.Kill()
		<-p.done
		p.cmd = nil
	}
	if p.closeBudget != nil {
		p.closeBudget()
		p.closeBudget = nil
	}
	if p.dir != "" {
		_ = os.RemoveAll(p.dir)
		p.dir = ""
	}
}

func (p *relayProcess) listening() bool {
	addr, err := netip.ParseAddrPort(p.slot.Listen)
	if err != nil {
		return false
	}
	if addr.Addr().IsUnspecified() {
		addr = netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), addr.Port())
	}
	d := net.Dialer{Timeout: 200 * time.Millisecond}
	c, err := d.DialContext(p.ctx, "tcp4", addr.String())
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func (p *relayProcess) start() bool {
	cfg, err := p.config()
	if err != nil {
		return false
	}
	p.dir, err = os.MkdirTemp("", "sm-relay-")
	if err != nil {
		return false
	}
	path := filepath.Join(p.dir, "relay.toml")
	if os.WriteFile(path, cfg, 0600) != nil {
		return false
	}
	// Do not attribute a pre-existing listener to the new worker.
	reservation, err := (&net.ListenConfig{}).Listen(p.ctx, "tcp4", p.slot.Listen)
	if err != nil {
		return false
	}
	rpc, err := (&net.ListenConfig{}).Listen(p.ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		_ = reservation.Close()
		return false
	}
	rpcAddr := rpc.Addr().String()
	_ = rpc.Close()
	args := []string{"--state-dir", p.dir, "--disable-env-parsing", "--rpc-portal", rpcAddr, "--rpc-portal-whitelist", "::1/128", "-c", path}
	if p.slot.Metered {
		if p.openBudget() != nil {
			_ = reservation.Close()
			return false
		}
		// Stock cores must reject the invocation even if the executable changed after the version probe.
		args = append([]string{"--solomast-meter-v1"}, args...)
	}
	cmd := exec.CommandContext(p.ctx, p.core, args...) //nolint:gosec // G204: The service unit fixes the executable. No user-controlled command line.
	cmd.Dir = p.dir
	cmd.Env = []string{"HOME=" + p.dir, "TMPDIR=" + p.dir}
	_ = reservation.Close()
	if cmd.Start() != nil {
		return false
	}
	p.cmd = cmd
	done := make(chan struct{})
	p.done = done
	go func() { _ = cmd.Wait(); close(done) }()
	timeout := time.NewTimer(4 * time.Second)
	defer timeout.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-p.ctx.Done():
			return false
		case <-done:
			return false
		case <-timeout.C:
			return false
		case <-tick.C:
			if p.listening() {
				_ = os.Remove(path)
				return true
			}
		}
	}
}

func (p *relayProcess) apply(enabled bool) string {
	if !enabled {
		p.stop()
		p.retry = time.Time{}
		return "stopped"
	}
	if p.meter != nil {
		if state := p.meter.state(); state != "" {
			p.stop()
			p.retry = time.Time{}
			return state
		}
	}
	if p.cmd != nil {
		select {
		case <-p.done:
			p.stop()
		default:
			if p.listening() {
				return "listening"
			}
			return "failed"
		}
	}
	if time.Now().Before(p.retry) {
		return "failed"
	}
	p.retry = time.Now().Add(5 * time.Second)
	if !p.start() {
		p.stop()
		return "failed"
	}
	return "listening"
}
