package meshspec

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/pelletier/go-toml/v2"

	"solomast/internal/platform/webspec"
)

// Grant is the device's private enrollment. Connection options are never persisted.
type Grant struct {
	STUNServers []string  `json:"stunServers,omitempty"`
	AllowTun    bool      `json:"allowTun,omitempty"`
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

// Valid checks the same endpoint and credential constraints in both processes.
func (g Grant) Valid() bool {
	src, err := netip.ParsePrefix(g.Address)
	dst, e := netip.ParseAddrPort(g.Destination)
	credential, decodeErr := base64.StdEncoding.DecodeString(g.Credential)
	if err != nil || e != nil || !src.Addr().Is4() || !src.Addr().IsPrivate() || !src.Masked().Addr().IsPrivate() || !dst.Addr().IsPrivate() || !src.Contains(dst.Addr()) || dst.Addr() == src.Addr() || dst.Port() == 0 ||
		decodeErr != nil || len(credential) != 32 || g.LocalPort < 1024 || g.ValidUntil.IsZero() ||
		strings.TrimSpace(g.Label) == "" || len(g.Label) > 100 || strings.IndexFunc(g.Label, unicode.IsControl) >= 0 ||
		!webspec.Hostname(g.Network) || len(g.Peers) == 0 || len(g.Peers) > 16 {
		return false
	}
	if len(g.RelayIDs) > len(g.Peers) || !ValidSTUN(g.STUNServers) {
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

// Hostname fits all UUID bits into the upstream 32-byte limit.
func (g Grant) Hostname() string { return strings.ReplaceAll(g.InstanceID, "-", "") }

// InterfaceName fits the Linux and Windows interface name limits.
func (g Grant) InterfaceName() string {
	host := g.Hostname()
	return "sm" + host[:min(len(host), 12)]
}

// LocalTarget binds the service to loopback only.
func (g Grant) LocalTarget() string { return fmt.Sprintf("127.0.0.1:%d", g.LocalPort) }

// RelayEnvironment binds the specialized client's comparison to the exact approved endpoints.
// Legacy profiles without the enrollment order keep native routing.
func (g Grant) RelayEnvironment(env []string, observe bool) []string {
	dst, err := netip.ParseAddrPort(g.Destination)
	if err != nil || len(g.RelayIDs) < 2 || len(g.Peers) != len(g.RelayIDs)+1 || !g.Valid() {
		return env
	}
	relays := make(map[string]string, len(g.RelayIDs))
	seen := map[string]bool{g.Peers[0]: true}
	for i, name := range g.RelayIDs {
		peer := g.Peers[i+1]
		key := "sm-" + name
		if !strings.HasPrefix(peer, "tcp://") || seen[peer] || relays[key] != "" {
			return env
		}
		seen[peer] = true
		relays[key] = peer
	}
	raw, err := json.Marshal(struct {
		Target  string            `json:"target"`
		Relays  map[string]string `json:"relays"`
		Observe bool              `json:"observe"`
	}{dst.Addr().String(), relays, observe})
	if err != nil {
		return env
	}
	return append(env, "SOLOMAST_RELAY_POLICY="+string(raw))
}

// Config produces a closed set of options for the selected mode.
func (g Grant) Config(tun, p2p bool) ([]byte, error) {
	peers := make([]map[string]string, 0, len(g.Peers))
	for _, uri := range g.Peers {
		peers = append(peers, map[string]string{"uri": uri})
	}
	flags := map[string]any{"no_tun": true, "bind_device": false, "enable_ipv6": false, "disable_upnp": true, "disable_p2p": false, "p2p_only": false, "latency_first": false, "disable_relay_data": true, "relay_network_whitelist": "", "private_mode": true}
	// Empty port whitelists leave inbound traffic unrestricted in this core version.
	cfg := map[string]any{
		"instance_id": g.InstanceID, "instance_name": g.InstanceID, "hostname": g.Hostname(),
		"ipv4": g.Address, "listeners": []string{}, "stun_servers": []string{}, "stun_servers_v6": []string{}, "tcp_stun_servers": []string{},
		"network_identity": map[string]string{"network_name": g.Network},
		"secure_mode":      map[string]any{"enabled": true, "local_private_key": g.Credential},
		"tcp_whitelist":    []string{"0"}, "udp_whitelist": []string{"0"},
		"flags": flags,
		"peer":  peers, "port_forward": []map[string]string{{"proto": "tcp", "bind_addr": g.LocalTarget(), "dst_addr": g.Destination}},
	}
	// Never inherit public discovery servers or enable TCP traversal implicitly.
	flags["disable_tcp_hole_punching"] = true
	flags["disable_udp_hole_punching"] = !p2p
	if p2p {
		cfg["stun_servers"] = g.STUNServers
	}
	if tun {
		delete(cfg, "tcp_whitelist")
		delete(cfg, "udp_whitelist")
		delete(cfg, "port_forward")
		// An explicit empty list opts out of routes advertised by peers.
		cfg["routes"] = []string{}
		flags["no_tun"], flags["dev_name"] = false, g.InterfaceName()
	}
	return toml.Marshal(cfg)
}
