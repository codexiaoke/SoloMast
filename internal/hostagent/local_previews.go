package hostagent

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

func (s *LocalControlServer) stopShares() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.stopSharesLocked()
}

func (s LocalShare) stop() {
	if s.run != nil {
		s.run.cancel()
		// The worker signals completion before taking the registry lock.
		<-s.run.done
	} else if s.expiry != nil {
		s.expiry.Stop()
	}
}

func (s *LocalControlServer) stopSharesLocked() {
	for _, share := range s.shares {
		share.stop()
	}
	clear(s.shares)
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
	publish := r.URL.Path == "/v1/previews/publish"
	minutes := 120
	if publish {
		minutes = 1440
	}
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

	share := LocalShare{
		ID:          shareID,
		Kind:        "preview",
		Label:       label,
		LocalTarget: localTarget,
		ExpiresAt:   &expiresISO,
		CreatedBy:   createdBy,
	}
	if publish {
		result, err := s.publish(r.Context(), share, body.Port, expires)
		if err != nil {
			writeLocalJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		writeLocalJSON(w, http.StatusCreated, result)
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		writeLocalJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "daemon stopped"})
		return
	}
	// Expiry cannot depend on the desktop polling status or staying open.
	share.expiry = time.AfterFunc(time.Until(expires), func() { s.stopShare(shareID) })
	s.shares[shareID] = share
	if s.hostRole == HostRoleClientOnly {
		s.hostRole = HostRoleDevChannel
	}
	s.mu.Unlock()

	if s.logger != nil {
		s.logger.Info("local preview started", "share_id", shareID, "target", localTarget, "ttl_min", minutes)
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
		share.stop()
		delete(s.shares, id)
	}
	return ok
}
