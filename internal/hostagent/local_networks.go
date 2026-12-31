package hostagent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/pelletier/go-toml/v2"

	"solomast/internal/platform/webspec"
)

// LocalNetwork reports local forwarding readiness separately from peer reachability.
type LocalNetwork struct {
	LocalShare
	State string       `json:"state"`
	Path  *NetworkPath `json:"path,omitempty"`
}

type meshGrant struct {
	PanelURL    string    `json:"panelUrl"`
	InstanceID  string    `json:"instanceId"`
	Network     string    `json:"network"`
	Label       string    `json:"label"`
	Address     string    `json:"address"`
	Credential  string    `json:"credential"`
	Peers       []string  `json:"peers"`
	RelayIDs    []string  `json:"relayIds,omitempty"`
	LocalPort   uint16    `json:"localPort"`
	Destination string    `json:"destination"`
	ValidUntil  time.Time `json:"validUntil"`
}

func (s *LocalControlServer) networkProfile(instance, panel string) (meshGrant, bool) {
	var g meshGrant
	key, err := uuid.Parse(instance)
	if err != nil || key == uuid.Nil || key.String() != instance || panel == "" {
		return g, false
	}
	if readPrivateProfile(s.stateDir, "mesh-"+instance+".json", &g) != nil || g.PanelURL != panel || g.InstanceID != instance {
		return g, false
	}
	return g, g.valid()
}

func (g meshGrant) valid() bool {
	src, err := netip.ParsePrefix(g.Address)
	dst, e := netip.ParseAddrPort(g.Destination)
	credential, decodeErr := base64.StdEncoding.DecodeString(g.Credential)
	if err != nil || e != nil || !src.Addr().Is4() || !src.Addr().IsPrivate() || !src.Masked().Addr().IsPrivate() || !dst.Addr().IsPrivate() || !src.Contains(dst.Addr()) || dst.Addr() == src.Addr() || dst.Port() == 0 ||
		decodeErr != nil || len(credential) != 32 || g.LocalPort < 1024 || g.ValidUntil.IsZero() ||
		strings.TrimSpace(g.Label) == "" || len(g.Label) > 100 || strings.IndexFunc(g.Label, unicode.IsControl) >= 0 ||
		!webspec.Hostname(g.Network) || len(g.Peers) == 0 || len(g.Peers) > 16 {
		return false
	}
	if len(g.RelayIDs) > len(g.Peers) {
		return false
	}
	for _, name := range g.RelayIDs {
		if len(name) > 29 || !webspec.Hostname(name) || strings.Contains(name, ".") {
			return false
		}
	}
	for _, peer := range g.Peers {
		u, err := url.Parse(peer)
		if err != nil || (u.Scheme != "tcp" && u.Scheme != "udp") || peer != u.Scheme+"://"+u.Host || !webspec.Hostname(u.Hostname()) {
			return false
		}
		port, err := strconv.ParseUint(u.Port(), 10, 16)
		if err != nil || port == 0 {
			return false
		}
	}
	return true
}

func (g meshGrant) share() LocalShare {
	expiry := g.ValidUntil.UTC().Format(time.RFC3339)
	return LocalShare{ID: g.InstanceID, Kind: "mesh", Label: g.Label, LocalTarget: fmt.Sprintf("127.0.0.1:%d", g.LocalPort), Destination: g.Destination, VirtualAddress: g.Address, ExpiresAt: &expiry, CreatedBy: "cli"}
}

func (s *LocalControlServer) handleNetworks(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	panel, epoch := s.panelURL, s.grantEpoch
	s.mu.Unlock()
	result := make(map[string]LocalNetwork)
	entries, err := os.ReadDir(filepath.Join(s.stateDir, "network-grants"))
	if s.stateDir == "" || (err != nil && !os.IsNotExist(err)) {
		writeLocalJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "network profiles unavailable"})
		return
	}
	for _, entry := range entries {
		name, ok := strings.CutPrefix(entry.Name(), "mesh-")
		if !ok || !strings.HasSuffix(name, ".json") || !entry.Type().IsRegular() {
			continue
		}
		g, valid := s.networkProfile(strings.TrimSuffix(name, ".json"), panel)
		if !valid {
			continue
		}
		state := "disconnected"
		if !time.Now().Before(g.ValidUntil) {
			state = "expired"
		}
		result[g.InstanceID] = LocalNetwork{LocalShare: g.share(), State: state}
	}
	s.mu.Lock()
	if epoch != s.grantEpoch {
		clear(result)
	}
	for _, v := range s.shares {
		if v.Kind == "mesh" {
			state := "starting"
			if v.ready {
				state = "listening"
			}
			n := LocalNetwork{LocalShare: v, State: state}
			if v.path != nil {
				n.Path = v.path.Load()
			}
			result[v.ID] = n
		}
	}
	s.mu.Unlock()
	list := make([]LocalNetwork, 0, len(result))
	for _, v := range result {
		list = append(list, v)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	writeLocalJSON(w, http.StatusOK, map[string]any{"networks": list})
}

func (s *LocalControlServer) handleConnectNetwork(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	panel, epoch := s.panelURL, s.grantEpoch
	s.mu.Unlock()
	grant, ok := s.networkProfile(r.PathValue("id"), panel)
	if !ok || !time.Now().Before(grant.ValidUntil) {
		writeLocalJSON(w, http.StatusForbidden, map[string]string{"error": "network grant invalid or expired"})
		return
	}
	var options struct {
		Observe bool `json:"observe"`
	}
	if r.ContentLength != 0 {
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128))
		d.DisallowUnknownFields()
		if d.Decode(&options) != nil || d.Decode(new(any)) != io.EOF {
			writeLocalJSON(w, 400, map[string]string{"error": "invalid connection options"})
			return
		}
	}
	local := grant.share()
	if options.Observe {
		cli := filepath.Join(filepath.Dir(s.meshPath), "easytier-cli")
		if f, err := os.Stat(cli); err != nil || !f.Mode().IsRegular() || f.Mode().Perm()&0111 == 0 {
			writeLocalJSON(w, 409, map[string]string{"error": "install the EasyTier CLI to inspect routes"})
			return
		}
		local.path = new(atomic.Pointer[NetworkPath])
		local.path.Store(NetworkPath{State: "unknown"}.observed(nil, time.Now().UTC()))
	}
	if r.UserAgent() == "SoloMast-Desktop" {
		local.CreatedBy = "desktop"
	}
	share, err := s.startShare(r.Context(), local, epoch, grant.ValidUntil, func(ctx context.Context, ready chan<- struct{}) {
		s.runNetwork(ctx, grant, ready, local.path)
	})
	if err != nil {
		writeLocalJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeLocalJSON(w, http.StatusCreated, LocalNetwork{LocalShare: share, State: "listening"})
}

func (g meshGrant) config() ([]byte, error) {
	peers := make([]map[string]string, 0, len(g.Peers))
	for _, uri := range g.Peers {
		peers = append(peers, map[string]string{"uri": uri})
	}
	// Empty port whitelists leave inbound traffic unrestricted in this core version.
	return toml.Marshal(map[string]any{
		"instance_id": g.InstanceID, "instance_name": g.InstanceID, "hostname": g.hostname(),
		"ipv4": g.Address, "listeners": []string{}, "stun_servers": []string{}, "stun_servers_v6": []string{}, "tcp_stun_servers": []string{},
		"network_identity": map[string]string{"network_name": g.Network},
		"secure_mode":      map[string]any{"enabled": true, "local_private_key": g.Credential},
		"tcp_whitelist":    []string{"0"}, "udp_whitelist": []string{"0"},
		"flags": map[string]any{"no_tun": true, "bind_device": false, "enable_ipv6": false, "disable_upnp": true, "disable_p2p": false, "p2p_only": false, "latency_first": false, "disable_relay_data": true, "relay_network_whitelist": "", "private_mode": true},
		"peer":  peers, "port_forward": []map[string]string{{"proto": "tcp", "bind_addr": g.share().LocalTarget, "dst_addr": g.Destination}},
	})
}

func (s *LocalControlServer) runNetwork(ctx context.Context, g meshGrant, ready chan<- struct{}, sample *atomic.Pointer[NetworkPath]) {
	addr := g.share().LocalTarget
	var lc net.ListenConfig
	reservation, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return
	}
	defer func() { _ = reservation.Close() }()
	dir, err := os.MkdirTemp("", "sm-mesh-")
	if err != nil {
		return
	}
	defer func() { _ = os.RemoveAll(dir) }()
	cfg, err := g.config()
	path := filepath.Join(dir, "network.toml")
	if err != nil || os.WriteFile(path, cfg, 0600) != nil {
		return
	}
	// Core's default port scan can select the same loopback port for two instances on macOS.
	rpc, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return
	}
	rpcAddr := rpc.Addr().String()
	_ = rpc.Close()
	// The core cannot authenticate local users. The IPv4 socket stays inaccessible unless this connection opts in.
	whitelist := "::1/128"
	if sample != nil {
		whitelist = "127.0.0.1/32"
	}
	cmd := exec.CommandContext(ctx, s.meshPath, "--state-dir", dir, "--disable-env-parsing", "--rpc-portal", rpcAddr, "--rpc-portal-whitelist", whitelist, "-c", path) //nolint:gosec // G204: Both executable and arguments are selected by the daemon.
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir}
	_ = reservation.Close()
	if cmd.Start() != nil {
		return
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	defer func() { _ = cmd.Process.Kill(); <-done }()
	timeout := time.NewTimer(6 * time.Second)
	defer timeout.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-timeout.C:
			return
		case <-tick.C:
			d := net.Dialer{Timeout: 200 * time.Millisecond}
			conn, err := d.DialContext(ctx, "tcp", addr)
			if err != nil {
				continue
			}
			_ = conn.Close()
			_ = os.Remove(path)
			ready <- struct{}{}
			if sample != nil {
				s.watchPath(ctx, g, rpcAddr, dir, done, sample)
				return
			}
			select {
			case <-ctx.Done():
			case <-done:
			}
			return
		}
	}
}
