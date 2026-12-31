package hostagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"solomast/internal/platform/meshspec"

	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

type networkRequest struct {
	token      string
	panel      string
	timer      *time.Timer
	cancel     context.CancelFunc
	invitation string
	preview    NetworkOffer
}

// NetworkRequestCode can be approved by the panel but cannot be used to claim a key.
type NetworkRequestCode struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// NetworkOffer is the non-secret confirmation displayed before a local installation.
type NetworkOffer struct {
	STUN           string    `json:"stun,omitempty"`
	AllowTun       bool      `json:"allowTun,omitempty"`
	Label          string    `json:"label"`
	InstanceID     string    `json:"instanceId"`
	VirtualAddress string    `json:"virtualAddress"`
	LocalTarget    string    `json:"localTarget"`
	Destination    string    `json:"destination"`
	ExpiresAt      time.Time `json:"expiresAt"`
	Confirmed      bool      `json:"confirmed"`
	RelayCount     int       `json:"relayCount"`
	candidates     string
}

type enrollmentReply struct {
	STUNServers                                                               []string
	AllowTun                                                                  bool
	Relays                                                                    []struct{ ID, Peer string }
	Label, InstanceID, Address, Destination, Peer, Network, Credential, State string
	ValidUntil                                                                time.Time
}

// SetPanelPinLookup binds certificate trust to the same authority approved during login.
func (s *LocalControlServer) SetPanelPinLookup(fn func(string) string) { s.panelPin = fn }

func (s *LocalControlServer) clearRequestLocked() {
	if p := s.pendingMesh; p != nil {
		s.pendingMesh = nil
		p.timer.Stop()
		if p.cancel != nil {
			p.cancel()
		}
	}
}

func panelAddress(panel string) (*url.URL, bool) {
	u, err := url.Parse(panel)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.TrimRight(panel, "/") != u.Scheme+"://"+u.Host {
		return nil, false
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	return u, u.Scheme == "https" || u.Scheme == "http" && ip.IsLoopback()
}

func (s *LocalControlServer) handleNetworkRequest(w http.ResponseWriter, _ *http.Request) {
	token, err := crypto.RandomToken(32)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := panelAddress(s.panelURL); !ok || s.closed || s.stateDir == "" || s.hostRole == HostRoleClientOnly || err != nil {
		writeLocalJSON(w, 403, map[string]string{"error": "enable device connections and configure a trusted HTTPS panel"})
		return
	}
	if s.pendingMesh != nil && s.pendingMesh.cancel != nil {
		writeLocalJSON(w, 409, map[string]string{"error": "enrollment in progress"})
		return
	}
	s.clearRequestLocked()
	p := &networkRequest{token: token, panel: s.panelURL}
	s.pendingMesh = p
	end := time.Now().UTC().Add(10 * time.Minute)
	p.timer = time.AfterFunc(time.Until(end), func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.pendingMesh == p {
			s.clearRequestLocked()
		}
	})
	writeLocalJSON(w, 201, NetworkRequestCode{Code: crypto.HashToken(token), ExpiresAt: end})
}

func (p *networkRequest) exchange(ctx context.Context, client *http.Client, invitation, action string) (enrollmentReply, error) {
	ws, member, _ := strings.Cut(invitation, ".")
	var out enrollmentReply
	body, _ := json.Marshal(map[string]string{"memberId": member, "action": action})
	endpoint := strings.TrimRight(p.panel, "/") + "/api/v1/workspaces/" + ws + "/virtual-networks/enrollment"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return out, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.token)
	resp, err := client.Do(req) //nolint:gosec // G704: The daemon's fixed panel origin and two validated TypeIDs are the only URL inputs.
	if err != nil {
		return out, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16385))
	if err != nil || resp.StatusCode != 200 || len(data) > 16384 || json.Unmarshal(data, &out) != nil {
		return out, errors.New("panel rejected enrollment")
	}
	return out, nil
}

func (s *LocalControlServer) handleNetworkInvitation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Invitation string `json:"invitation"`
		Port       uint16 `json:"port"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil || in.Port < 1024 {
		writeLocalJSON(w, 400, map[string]string{"error": "invalid invitation or port"})
		return
	}
	ws, member, _ := strings.Cut(in.Invitation, ".")
	if _, err := id.ParseWorkspace(ws); err != nil || !id.ValidNetworkMember(member) {
		writeLocalJSON(w, 400, map[string]string{"error": "invalid invitation"})
		return
	}
	join := r.URL.Path == "/v1/networks/join"
	addr := "127.0.0.1:" + strconv.Itoa(int(in.Port))
	s.mu.Lock()
	p := s.pendingMesh
	if p == nil || p.cancel != nil || join && (p.invitation != in.Invitation || p.preview.LocalTarget != addr) {
		s.mu.Unlock()
		writeLocalJSON(w, 409, map[string]string{"error": "request expired, busy or not reviewed"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	p.cancel = cancel
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		p.cancel = nil
		s.mu.Unlock()
	}()
	offer, err := s.acceptNetwork(ctx, p, in.Invitation, in.Port, addr, join)
	if err != nil {
		writeLocalJSON(w, 409, map[string]string{"error": "check panel trust, invitation, issuer and local port"})
		return
	}
	writeLocalJSON(w, 200, offer)
}

func (s *LocalControlServer) acceptNetwork(ctx context.Context, p *networkRequest, ticket string, port uint16, addr string, join bool) (NetworkOffer, error) {
	var empty NetworkOffer
	invalid := errors.New("invalid network offer")
	u, _ := panelAddress(p.panel)
	var pin string
	if s.panelPin != nil {
		pin = s.panelPin(u.Host)
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: crypto.PanelTLSConfig(pin)}, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	action := "inspect"
	if join {
		action = "claim"
		// Avoid consuming a grant for an already occupied port. Connection still requires a separate action.
		ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", addr)
		if err != nil {
			return empty, err
		}
		defer func() { _ = ln.Close() }()
	}
	d, err := p.exchange(ctx, client, ticket, action)
	if err != nil {
		return empty, err
	}
	key, err := uuid.Parse(d.InstanceID)
	if err != nil || key == uuid.Nil || key.String() != d.InstanceID || !d.ValidUntil.After(time.Now()) {
		return empty, invalid
	}
	if len(d.Relays) > 15 || !meshspec.ValidSTUN(d.STUNServers) {
		return empty, invalid
	}
	// Refuse to install an endpoint set that changed since the user reviewed this offer.
	candidates, _ := json.Marshal(d.Relays)
	offer := NetworkOffer{STUN: strings.Join(d.STUNServers, ", "), AllowTun: d.AllowTun, RelayCount: len(d.Relays), candidates: crypto.HashToken(d.Network + "\x00" + d.Peer + "\x00" + string(candidates)), Label: d.Label, InstanceID: d.InstanceID, VirtualAddress: d.Address, Destination: d.Destination, LocalTarget: addr, ExpiresAt: d.ValidUntil.UTC()}
	s.mu.Lock()
	if s.pendingMesh != p || ctx.Err() != nil {
		s.mu.Unlock()
		return empty, invalid
	}
	if !join {
		p.preview, p.invitation = offer, ticket
		s.mu.Unlock()
		return offer, nil
	}
	g := meshGrant{STUNServers: d.STUNServers, AllowTun: d.AllowTun, PanelURL: p.panel, InstanceID: d.InstanceID, Network: d.Network, Label: d.Label, Address: d.Address, Credential: d.Credential, Peers: []string{d.Peer}, LocalPort: port, Destination: d.Destination, ValidUntil: d.ValidUntil}
	for _, r := range d.Relays {
		g.Peers = append(g.Peers, r.Peer)
		g.RelayIDs = append(g.RelayIDs, r.ID)
	}
	expected := p.preview
	// The issuer rounds down to whole seconds and cannot extend the approved lifetime.
	expected.ExpiresAt = offer.ExpiresAt
	if offer != expected || offer.ExpiresAt.After(p.preview.ExpiresAt) || d.State != "issued" || !meshspec.Grant(g).Valid() {
		s.mu.Unlock()
		return empty, invalid
	}
	err = s.installGrant(g)
	s.mu.Unlock()
	if err != nil {
		return empty, err
	}
	ack, err := p.exchange(ctx, client, ticket, "confirm")
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pendingMesh != p {
		return empty, invalid
	}
	offer.Confirmed = err == nil && ack.State == "installed" && ack.InstanceID == g.InstanceID
	s.clearRequestLocked()
	return offer, nil
}

// The private temporary file becomes visible atomically, without replacing an existing profile.
func (s *LocalControlServer) installGrant(g meshGrant) error {
	if err := os.MkdirAll(s.stateDir, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.stateDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if err := root.MkdirAll("network-grants", 0700); err != nil {
		return err
	}
	dir, err := root.Lstat("network-grants")
	if err != nil || !dir.IsDir() || !secureGrantDir(filepath.Join(s.stateDir, "network-grants"), dir) {
		return errors.New("invalid grant directory")
	}
	tmp := filepath.Join("network-grants", "."+uuid.NewString())
	file, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(tmp) }()
	err = json.NewEncoder(file).Encode(g)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return root.Link(tmp, filepath.Join("network-grants", "mesh-"+g.InstanceID+".json"))
}
