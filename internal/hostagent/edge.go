package hostagent

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
)

// EnableEdge enables local pairing before the Linux client starts serving its socket.
func (s *LocalControlServer) EnableEdge() {
	s.edge = &Daemon{logger: s.logger, policies: s.policies, state: s.stateDir}
	policy := s.policies.Load()
	// Remote file writes must never reach the device key or the CLI configuration.
	policy.restrictedRoot = filepath.Join(filepath.Dir(s.stateDir), "device-files")
	s.policies.Swap(policy)
}

func (s *LocalControlServer) paired() bool {
	_, err := os.Stat(filepath.Join(s.stateDir, "identity.json"))
	return err == nil
}

func (s *LocalControlServer) stopEdgeLocked() {
	if s.cancelPair != nil {
		s.cancelPair()
	}
	if s.resetEdge != nil {
		s.resetEdge()
	}
}

// RunEdge serializes reconnects so changing roles cannot leave a second session running.
func (s *LocalControlServer) RunEdge(ctx context.Context) error {
	for ctx.Err() == nil {
		s.mu.Lock()
		session, cancel := context.WithCancel(ctx)
		s.resetEdge = cancel
		panel := s.panelURL
		ready := s.hostRole == HostRoleEdgeNode && panel != "" && s.paired()
		s.mu.Unlock()
		if ready {
			if err := s.edge.run(session, panel); err != nil {
				cancel()
				return err
			}
		} else {
			<-session.Done()
		}
		cancel()
	}
	return nil
}

func matchesPanel(address, panel string) bool {
	u, err := url.Parse(panel)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return false
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || !strings.EqualFold(host, u.Hostname()) {
		return false
	}
	n, err := strconv.ParseUint(port, 10, 16)
	return err == nil && n > 0
}

func edgeInvitation(code, panel string) (proto.Invitation, error) {
	inv, err := decodeInvitation(code)
	if err != nil || !matchesPanel(inv.Address, panel) || len(inv.Token) < 32 {
		return proto.Invitation{}, errors.New("invalid invitation or gateway does not match the configured panel")
	}
	if _, err := id.ParseWorkspace(inv.Workspace); err != nil {
		return proto.Invitation{}, errors.New("invalid invitation workspace")
	}
	return inv, nil
}

// InvitationGateway returns only the destination for a local pairing confirmation.
func InvitationGateway(code, panel string) (string, error) {
	inv, err := edgeInvitation(code, panel)
	return inv.Address, err
}

func (s *LocalControlServer) handlePair(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		writeLocalJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid invitation"})
		return
	}

	s.mu.Lock()
	if s.hostRole != HostRoleEdgeNode || s.paired() || s.cancelPair != nil {
		s.mu.Unlock()
		writeLocalJSON(w, http.StatusConflict, map[string]string{"error": "pairing unavailable"})
		return
	}
	inv, err := edgeInvitation(req.Code, s.panelURL)
	if err != nil {
		s.mu.Unlock()
		writeLocalJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid invitation or gateway"})
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	s.cancelPair = cancel
	s.mu.Unlock()

	// Do not consume the single-use code if the local directories are unavailable.
	status := http.StatusInternalServerError
	if err = os.MkdirAll(s.stateDir, 0o700); err == nil {
		err = os.MkdirAll(s.policies.Load().restrictedRoot, 0o700)
	}
	var device identity
	if err == nil {
		device, err = enroll(ctx, inv)
		if err != nil {
			status = http.StatusBadGateway
		}
	}

	// Unbind and role changes cancel an in-flight enrollment before it can publish a key.
	s.mu.Lock()
	s.cancelPair = nil
	if ctx.Err() != nil {
		status = http.StatusConflict
	} else if err == nil && saveIdentity(s.stateDir, device) == nil {
		status = http.StatusOK
		s.stopEdgeLocked()
	}
	s.mu.Unlock()
	writeLocalJSON(w, status, map[string]bool{"paired": status == http.StatusOK})
}
