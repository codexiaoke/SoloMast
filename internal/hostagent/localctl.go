package hostagent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// HostRole represents the three selectable local machine modes.
type HostRole string

const (
	// HostRoleClientOnly disables background hosting and device pairing.
	HostRoleClientOnly HostRole = "client_only"
	// HostRoleDevChannel allows local tunnels and dev previews without remote host ops.
	HostRoleDevChannel HostRole = "dev_channel"
	// HostRoleEdgeNode exposes the machine as a managed edge device within local safety switches.
	HostRoleEdgeNode HostRole = "edge_node"
)

// LocalShare describes one active local tunnel or time-limited development preview.
type LocalShare struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"`
	Label       string  `json:"label"`
	LocalTarget string  `json:"localTarget"`
	PublicURL   *string `json:"publicUrl"`
	ExpiresAt   *string `json:"expiresAt"`
	CreatedBy   string  `json:"createdBy"`
	expiry      *time.Timer
}

// LocalControlStatus is returned by GET /v1/status to both Electron desktop and solomast CLI.
type LocalControlStatus struct {
	Connected        bool         `json:"connected"`
	Paired           bool         `json:"paired"`
	GatewayConnected *bool        `json:"gatewayConnected,omitempty"`
	Installed        bool         `json:"installed"`
	HostRole         HostRole     `json:"hostRole"`
	HostingMode      string       `json:"hostingMode"`
	PrivilegeMode    string       `json:"privilegeMode"`
	RemotePaused     bool         `json:"remotePaused"`
	DaemonVersion    string       `json:"daemonVersion"`
	ActiveShares     int          `json:"activeShares"`
	Shares           []LocalShare `json:"shares"`
}

// LocalControlServer serves a user-private HTTP-over-Unix-Socket control plane
// so Electron desktop and solomast CLI can manage shares, host identity, and
// emergency unbind even when the remote panel is unreachable.
type LocalControlServer struct {
	logger     *slog.Logger
	policies   *PolicyStore
	socketPath string
	stateDir   string
	version    string

	mu         sync.Mutex
	hostRole   HostRole
	panelURL   string
	shares     map[string]LocalShare
	edge       *Daemon
	resetEdge  context.CancelFunc
	cancelPair context.CancelFunc
}

// NewLocalControlServer initializes the local control plane for solomast-device.
func NewLocalControlServer(
	logger *slog.Logger,
	policies *PolicyStore,
	socketPath string,
	stateDir string,
	version string,
	initialRole HostRole,
) *LocalControlServer {
	if initialRole == "" {
		initialRole = HostRoleClientOnly
	}
	return &LocalControlServer{
		logger:     logger,
		policies:   policies,
		socketPath: socketPath,
		stateDir:   stateDir,
		version:    version,
		hostRole:   initialRole,
		shares:     make(map[string]LocalShare),
	}
}

// SetInitialPanelURL seeds the configured primary panel URL loaded from shared config on boot.
func (s *LocalControlServer) SetInitialPanelURL(panelURL string) {
	s.mu.Lock()
	s.panelURL = strings.TrimSpace(panelURL)
	s.mu.Unlock()
}

// Serve binds the private local Unix socket and serves until ctx is canceled.
func (s *LocalControlServer) Serve(ctx context.Context) error {
	if s.socketPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.socketPath), 0o700); err != nil {
		return fmt.Errorf("create local control socket dir: %w", err)
	}
	_ = os.Remove(s.socketPath)

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "unix", s.socketPath)
	if err != nil {
		return fmt.Errorf("listen local control socket: %w", err)
	}
	// Restrict socket access strictly to the current OS user.
	if err := os.Chmod(s.socketPath, 0o600); err != nil {
		_ = ln.Close()
		return fmt.Errorf("chmod local control socket: %w", err)
	}

	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	closed := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(closed)
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		_ = os.Remove(s.socketPath)
	})

	err = srv.Serve(ln)
	if !stop() {
		<-closed
	}
	s.stopShares()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Handler returns the HTTP handler for the local control plane (usable in tests directly).
func (s *LocalControlServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/status", s.handleStatus)
	mux.HandleFunc("POST /v1/mode", s.handleMode)
	if s.edge != nil {
		mux.HandleFunc("POST /v1/pair", s.handlePair)
	}
	mux.HandleFunc("POST /v1/previews", s.handleCreatePreview)
	mux.HandleFunc("DELETE /v1/previews/{id}", s.handleDeleteShare)
	mux.HandleFunc("DELETE /v1/shares/{id}", s.handleDeleteShare)
	mux.HandleFunc("POST /v1/emergency/unbind", s.handleEmergencyUnbind)
	return mux
}

func (s *LocalControlServer) stopShares() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopSharesLocked()
}

func (s *LocalControlServer) stopSharesLocked() {
	for _, share := range s.shares {
		share.expiry.Stop()
	}
	clear(s.shares)
}

func (s *LocalControlServer) snapshotStatus() LocalControlStatus {
	s.mu.Lock()
	defer s.mu.Unlock()

	list := make([]LocalShare, 0, len(s.shares))
	for _, share := range s.shares {
		list = append(list, share)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].ID < list[j].ID
	})

	policy := s.policies.Load()
	hostingMode := string(policy.HostingMode)
	if s.hostRole != HostRoleEdgeNode {
		hostingMode = "unpaired"
	}

	status := LocalControlStatus{
		Connected:     true,
		Installed:     true,
		HostRole:      s.hostRole,
		HostingMode:   hostingMode,
		PrivilegeMode: string(policy.PrivilegeMode),
		RemotePaused:  policy.RemotePaused,
		DaemonVersion: s.version,
		ActiveShares:  len(list),
		Shares:        list,
	}
	if s.edge != nil {
		status.Paired = s.paired()
		status.GatewayConnected = new(s.hostRole == HostRoleEdgeNode && s.edge.online.Load())
	}
	return status
}

func (s *LocalControlServer) handleStatus(w http.ResponseWriter, _ *http.Request) {
	writeLocalJSON(w, http.StatusOK, s.snapshotStatus())
}

func (s *LocalControlServer) handleMode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Role         *HostRole `json:"role"`
		HostingMode  *string   `json:"hostingMode"`
		RemotePaused *bool     `json:"remotePaused"`
		PanelURL     *string   `json:"panelUrl"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&body); err != nil {
		writeLocalJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json payload"})
		return
	}

	s.mu.Lock()
	policy := s.policies.Load()
	oldRole, oldPanel := s.hostRole, s.panelURL

	if body.Role != nil {
		switch *body.Role {
		case HostRoleClientOnly, HostRoleDevChannel, HostRoleEdgeNode:
			s.hostRole = *body.Role
		default:
			s.mu.Unlock()
			writeLocalJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid host role"})
			return
		}
	}
	if body.HostingMode != nil {
		switch HostingMode(*body.HostingMode) {
		case HostingModeRestricted, HostingModeFull:
			policy.HostingMode = HostingMode(*body.HostingMode)
		}
	}
	if body.RemotePaused != nil {
		policy.RemotePaused = *body.RemotePaused
	}
	if body.PanelURL != nil {
		s.panelURL = strings.TrimSpace(*body.PanelURL)
	}
	if s.hostRole != HostRoleEdgeNode {
		// Non-edge roles never allow remote terminal or administrative operations.
		policy.HostingMode = HostingModeRestricted
		policy.RootAccess = false
		policy.AllowTerminal = false
		policy.AllowApps = false
		policy.PrivilegeMode = PrivilegeNone
	}
	s.policies.Swap(policy)
	if oldRole != s.hostRole || oldPanel != s.panelURL {
		s.stopEdgeLocked()
		if oldPanel != s.panelURL || s.hostRole == HostRoleClientOnly {
			s.stopSharesLocked()
		}
	}
	s.mu.Unlock()

	writeLocalJSON(w, http.StatusOK, s.snapshotStatus())
}

func (s *LocalControlServer) handleCreatePreview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Port       int    `json:"port"`
		Label      string `json:"label"`
		TTLMinutes *int   `json:"ttlMinutes"`
		CreatedBy  string `json:"createdBy"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&body); err != nil {
		writeLocalJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid preview request"})
		return
	}
	if body.Port < 1 || body.Port > 65535 {
		writeLocalJSON(w, http.StatusBadRequest, map[string]string{"error": "port must be in 1..65535"})
		return
	}
	minutes := 120
	if body.TTLMinutes != nil {
		minutes = *body.TTLMinutes
	}
	if minutes < 1 || minutes > 7*24*60 {
		writeLocalJSON(w, http.StatusBadRequest, map[string]string{"error": "preview duration must be between one minute and seven days"})
		return
	}
	label := strings.TrimSpace(body.Label)
	if label == "" {
		label = fmt.Sprintf("localhost:%d", body.Port)
	}
	createdBy := body.CreatedBy
	if createdBy != "cli" && createdBy != "mcp" && createdBy != "panel" {
		createdBy = "desktop"
	}

	shareID := "prv_" + randomHex(6)
	expires := time.Now().UTC().Add(time.Duration(minutes) * time.Minute)
	expiresISO := expires.Format(time.RFC3339)
	localTarget := fmt.Sprintf("127.0.0.1:%d", body.Port)

	s.mu.Lock()
	share := LocalShare{
		ID:          shareID,
		Kind:        "preview",
		Label:       label,
		LocalTarget: localTarget,
		ExpiresAt:   &expiresISO,
		CreatedBy:   createdBy,
	}
	// Expiry cannot depend on the desktop polling status or staying open.
	share.expiry = time.AfterFunc(time.Until(expires), func() { s.stopShare(shareID) })
	s.shares[shareID] = share
	if s.hostRole == HostRoleClientOnly {
		s.hostRole = HostRoleDevChannel
	}
	s.mu.Unlock()

	if s.logger != nil {
		s.logger.Info("local preview started", "share_id", shareID, "target", localTarget, "ttl_min", body.TTLMinutes)
	}
	writeLocalJSON(w, http.StatusCreated, share)
}

func (s *LocalControlServer) handleDeleteShare(w http.ResponseWriter, r *http.Request) {
	shareID := r.PathValue("id")
	if shareID == "" {
		writeLocalJSON(w, http.StatusBadRequest, map[string]string{"error": "missing share id"})
		return
	}

	existed := s.stopShare(shareID)

	writeLocalJSON(w, http.StatusOK, map[string]bool{"stopped": existed})
}

func (s *LocalControlServer) stopShare(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	share, ok := s.shares[id]
	if ok {
		share.expiry.Stop()
		delete(s.shares, id)
	}
	return ok
}

func (s *LocalControlServer) handleEmergencyUnbind(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	s.stopSharesLocked()
	s.hostRole = HostRoleClientOnly
	policy := s.policies.Load()
	policy.RemotePaused = true
	policy.HostingMode = HostingModeRestricted
	policy.RootAccess = false
	policy.AllowTerminal = false
	policy.AllowApps = false
	policy.PrivilegeMode = PrivilegeNone
	s.policies.Swap(policy)
	s.stopEdgeLocked()
	if s.stateDir != "" {
		if err := os.Remove(filepath.Join(s.stateDir, "identity.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.mu.Unlock()
			writeLocalJSON(w, http.StatusInternalServerError, map[string]string{"error": "cannot remove device identity"})
			return
		}
	}
	s.mu.Unlock()
	writeLocalJSON(w, http.StatusOK, s.snapshotStatus())
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

func writeLocalJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
