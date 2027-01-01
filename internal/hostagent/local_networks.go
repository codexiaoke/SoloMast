package hostagent

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"solomast/internal/platform/meshspec"
)

// LocalNetwork reports local forwarding readiness separately from peer reachability.
type LocalNetwork struct {
	STUN string `json:"stun,omitempty"`
	LocalShare
	AllowTun bool         `json:"allowTun,omitempty"`
	State    string       `json:"state"`
	Path     *NetworkPath `json:"path,omitempty"`
}

type meshGrant meshspec.Grant

func (s *LocalControlServer) networkProfile(instance, panel string) (meshGrant, bool) {
	var g meshGrant
	key, err := uuid.Parse(instance)
	if err != nil || key == uuid.Nil || key.String() != instance || panel == "" {
		return g, false
	}
	if readPrivateProfile(s.stateDir, "mesh-"+instance+".json", &g) != nil || g.PanelURL != panel || g.InstanceID != instance {
		return g, false
	}
	return g, meshspec.Grant(g).Valid()
}

func (g meshGrant) share() LocalShare {
	expiry := g.ValidUntil.UTC().Format(time.RFC3339)
	return LocalShare{ID: g.InstanceID, Kind: "mesh", Label: g.Label, LocalTarget: meshspec.Grant(g).LocalTarget(), Destination: g.Destination, VirtualAddress: g.Address, ExpiresAt: &expiry, CreatedBy: "cli"}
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
		result[g.InstanceID] = LocalNetwork{STUN: strings.Join(g.STUNServers, ", "), LocalShare: g.share(), AllowTun: g.AllowTun && tunSupported, State: state}
	}
	s.mu.Lock()
	if epoch != s.grantEpoch {
		clear(result)
	}
	for _, v := range s.shares {
		if v.Kind == "mesh" {
			state := "starting"
			if v.ready {
				state = networkReadyState(v.tun)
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

func readNetworkOptions(w http.ResponseWriter, r *http.Request, options any) bool {
	if r.ContentLength == 0 {
		return true
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128))
	d.DisallowUnknownFields()
	if d.Decode(options) != nil || d.Decode(new(any)) != io.EOF {
		writeLocalJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid connection options"})
		return false
	}
	return true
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
		P2P     bool `json:"p2p"`
		Observe bool `json:"observe"`
		Tun     bool `json:"tun"`
	}
	if !readNetworkOptions(w, r, &options) {
		return
	}
	if options.P2P && len(grant.STUNServers) == 0 {
		writeLocalJSON(w, 403, map[string]string{"error": "no approved STUN servers for this network"})
		return
	}

	local := grant.share()
	if options.Tun {
		if !grant.AllowTun || options.Observe {
			writeLocalJSON(w, http.StatusForbidden, map[string]string{"error": "virtual interface requires explicit approval and cannot expose route observation"})
			return
		}
		if !canCreateTun(grant) {
			writeLocalJSON(w, http.StatusConflict, map[string]string{"error": "check virtual interface permissions and conflicting routes"})
			return
		}
		local.tun = true
		local.LocalTarget = meshspec.Grant(grant).InterfaceName()
	}
	if options.Observe {
		cli := filepath.Join(filepath.Dir(s.meshPath), "easytier-cli"+exeSuffix)
		if f, err := os.Stat(cli); err != nil || !f.Mode().IsRegular() || exeSuffix == "" && f.Mode().Perm()&0111 == 0 {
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
		s.runNetwork(ctx, grant, ready, local.path, options.Tun, options.P2P)
	})
	if err != nil {
		writeLocalJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeLocalJSON(w, http.StatusCreated, LocalNetwork{LocalShare: share, State: networkReadyState(share.tun)})
}

func (s *LocalControlServer) runNetwork(ctx context.Context, g meshGrant, ready chan<- struct{}, sample *atomic.Pointer[NetworkPath], tun, p2p bool) {
	if tun && (runtime.GOOS == "darwin" || runtime.GOOS == "windows") {
		s.runDesktopTunnel(ctx, g, p2p, ready)
		return
	}
	addr := g.share().LocalTarget
	var lc net.ListenConfig
	var reservation net.Listener
	if !tun {
		var err error
		reservation, err = lc.Listen(ctx, "tcp", addr)
		if err != nil {
			return
		}
		defer func() { _ = reservation.Close() }()
	}
	dir, err := os.MkdirTemp("", "sm-mesh-")
	if err != nil {
		return
	}
	defer func() { _ = os.RemoveAll(dir) }()
	cfg, err := meshspec.Grant(g).Config(tun, p2p)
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
	cmd.Env = meshspec.Grant(g).RelayEnvironment(coreEnvironment(dir), sample != nil)
	if reservation != nil {
		_ = reservation.Close()
	}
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
			if tun {
				if !g.interfaceReady() {
					continue
				}
				_ = os.Remove(path)
				ready <- struct{}{}
				monitorInterface(ctx, g, done)
				return
			}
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
