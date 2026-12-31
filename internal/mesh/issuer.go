package mesh

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/google/uuid"
	"solomast/internal/platform/meshspec"

	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/webspec"
)

// Issuer names a dedicated core and service selected by the deployment operator.
type Issuer struct {
	STUNServers []string       `json:"stunServers,omitempty"`
	Workspace   id.WorkspaceID `json:"workspaceId"`
	CIDR        string         `json:"cidr"`
	Network     string         `json:"network"`
	Instance    string         `json:"instanceId"`
	RPCPort     uint16         `json:"rpcPort"`
	Peer        string         `json:"peer"`
	Destination string         `json:"destination"`
	Relays      []Relay        `json:"relays,omitempty"`
}

func (i Issuer) binding() string {
	// A relocated local RPC listener cannot authorize a different core or target.
	i.RPCPort = 0
	// Adding a relay must never break revocation of existing device credentials.
	i.Relays = nil
	i.STUNServers = nil
	b, _ := json.Marshal(i)
	return crypto.HashToken(string(b))
}

func (i Issuer) valid() bool {
	_, wsErr := id.ParseWorkspace(i.Workspace.String())
	key, err := uuid.Parse(i.Instance)
	peer, e := url.Parse(i.Peer)
	dest, d := netip.ParseAddrPort(i.Destination)
	prefix, _ := netip.ParsePrefix(i.CIDR)
	if wsErr != nil || err != nil || key == uuid.Nil || key.String() != i.Instance || i.RPCPort == 0 || !webspec.Hostname(i.Network) || !validCIDR(i.CIDR) || d != nil || !prefix.Contains(dest.Addr()) || dest.Port() == 0 || e != nil {
		return false
	}
	octet := dest.Addr().As4()[3]
	port, e := strconv.ParseUint(peer.Port(), 10, 16)
	return octet > 0 && octet < 255 && e == nil && port > 0 && (peer.Scheme == "tcp" || peer.Scheme == "udp") && webspec.Hostname(peer.Hostname()) && i.Peer == peer.Scheme+"://"+peer.Host
}

// LoadIssuers accepts only local operator configuration, never parameters from the management API.
func LoadIssuers(path string) ([]Issuer, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.Open(path) //nolint:gosec // G304: The panel service unit selects this file.
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	invalid := errors.New("invalid or duplicate EasyTier issuer binding")
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 256<<10 || info.Mode().Perm()&0022 != 0 {
		return nil, invalid
	}
	var list []Issuer
	decoder := json.NewDecoder(io.LimitReader(f, 256<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&list) != nil || decoder.Decode(new(any)) != io.EOF {
		return nil, invalid
	}
	seen := map[string]bool{}
	nodes := map[string]id.WorkspaceID{}
	metered := map[string]bool{}
	targets := map[string]string{}
	assigned := map[string]string{}
	// Existing issuers may share a discovery address. No managed relay may take that address.
	for _, i := range list {
		seen["peer:"+i.Peer] = true
	}
	for _, i := range list {
		if !i.valid() || !meshspec.ValidSTUN(i.STUNServers) || len(i.Relays) > 15 {
			return nil, invalid
		}
		for _, r := range i.Relays {
			if !r.valid(i) || seen["slot:"+r.ID] || seen["peer:"+r.Peer] || seen["listen:"+r.Listen] {
				return nil, invalid
			}
			if r.DeviceID != "" {
				if _, err := id.ParseDevice(r.DeviceID); err != nil || r.Node == "" || assigned[r.DeviceID] != "" && assigned[r.DeviceID] != r.Node {
					return nil, invalid
				}
				assigned[r.DeviceID] = r.Node
			}
			if r.Node != "" {
				ws, ok := nodes[r.Node]
				k := "node:" + r.Node + ":" + i.Instance
				if ok && (ws != i.Workspace || metered[r.Node] != r.Metered || targets[r.Node] != r.DeviceID) || seen[k] {
					return nil, invalid
				}
				seen[k] = true
				nodes[r.Node] = i.Workspace
				metered[r.Node] = r.Metered
				targets[r.Node] = r.DeviceID
			}
			seen["slot:"+r.ID] = true
			seen["peer:"+r.Peer] = true
			seen["listen:"+r.Listen] = true
		}
		for _, key := range []string{"instance:" + i.Instance, "name:" + i.Network, i.Workspace.String() + ":" + i.CIDR} {
			if seen[key] {
				return nil, invalid
			}
			seen[key] = true
		}
	}
	return list, nil
}

func (i Issuer) run(ctx context.Context, cli string, result any, args ...string) error {
	if !filepath.IsAbs(cli) {
		return unavailable()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	argv := []string{"-p", "127.0.0.1:" + strconv.Itoa(int(i.RPCPort)), "-i", i.Instance, "-o", "json", "credential"}
	cmd := exec.CommandContext(ctx, cli, append(argv, args...)...) //nolint:gosec // G204: Only a trusted absolute binary with a fixed command and server-generated UUID.
	cmd.Env = []string{}
	// No CLI output, even on failure, may become a log line or an API error.
	stdout, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return unavailable()
	}
	data, err := io.ReadAll(io.LimitReader(stdout, 65537))
	if err != nil || len(data) > 65536 {
		cancel()
	}
	if cmd.Wait() != nil || err != nil || len(data) > 65536 || json.Unmarshal(bytes.TrimSpace(data), result) != nil {
		return unavailable()
	}
	return nil
}

func (i Issuer) issue(ctx context.Context, cli, instance string, end time.Time) (string, time.Time, error) {
	var r struct {
		ID     string `json:"credential_id"`
		Secret string `json:"credential_secret"`
		Expiry int64  `json:"expiry_unix,string"`
	}
	ttl := int(time.Until(end).Seconds())
	if ttl < 1 || ttl > 7*24*3600 || i.run(ctx, cli, &r, "generate", "--ttl", strconv.Itoa(ttl), "--credential-id", instance, "--reusable", "false") != nil {
		return "", time.Time{}, unavailable()
	}
	raw, err := base64.StdEncoding.DecodeString(r.Secret)
	expires := time.Unix(r.Expiry, 0).UTC()
	if err != nil || len(raw) != 32 || r.ID != instance || !expires.After(time.Now()) || expires.After(end.Add(time.Second)) {
		return "", time.Time{}, unavailable()
	}
	if expires.After(end) {
		expires = end
	}
	return r.Secret, expires, nil
}

func (i Issuer) revoke(ctx context.Context, cli, instance string) error {
	var r struct {
		Success bool `json:"success"`
	}
	if i.run(ctx, cli, &r, "revoke", instance) != nil {
		return unavailable()
	}
	if r.Success {
		return nil
	}
	// EasyTier 2.7 omits the false field for a missing ID. Confirm absence before completing a retry.
	var list struct {
		Credentials []struct {
			ID string `json:"credential_id"`
		} `json:"credentials"`
	}
	if i.run(ctx, cli, &list, "list") != nil {
		return unavailable()
	}
	for _, c := range list.Credentials {
		if c.ID == instance || c.ID == "" {
			return unavailable()
		}
	}
	return nil
}
