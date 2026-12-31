package hostagent

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalControlServerLifecycle(t *testing.T) {
	policies := NewPolicyStore(PolicySnapshot{
		HostingMode:   HostingModeRestricted,
		PrivilegeMode: PrivilegeNone,
	})
	ctl := NewLocalControlServer(nil, policies, "", t.TempDir(), "0.1.0-test", HostRoleClientOnly)
	handler := ctl.Handler()

	// 1. Initial status defaults to client_only with zero shares.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 status, got %d", rec.Code)
	}
	var status LocalControlStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.HostRole != HostRoleClientOnly || status.ActiveShares != 0 {
		t.Fatalf("unexpected initial status: %+v", status)
	}

	// 2. Switch to edge_node with panel URL.
	modeBody := bytes.NewBufferString(`{"role":"edge_node","hostingMode":"restricted","panelUrl":"https://panel.test"}`)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/mode", modeBody))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 mode switch, got %d", rec.Code)
	}

	// 3. Create a local preview share.
	previewBody := bytes.NewBufferString(`{"port":5173,"label":"web-dev","ttlMinutes":60,"createdBy":"cli"}`)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/previews", previewBody))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 create preview, got %d: %s", rec.Code, rec.Body.String())
	}
	var share LocalShare
	if err := json.Unmarshal(rec.Body.Bytes(), &share); err != nil {
		t.Fatalf("decode share: %v", err)
	}
	if share.LocalTarget != "127.0.0.1:5173" || share.PublicURL == nil {
		t.Fatalf("unexpected created share: %+v", share)
	}

	// 4. Delete the preview share.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/v1/shares/"+share.ID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 delete share, got %d", rec.Code)
	}

	// 5. Emergency unbind clears shares and resets role to client_only + paused.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/emergency/unbind", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 emergency unbind, got %d", rec.Code)
	}
	var after LocalControlStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &after); err != nil {
		t.Fatalf("decode emergency status: %v", err)
	}
	if after.HostRole != HostRoleClientOnly || !after.RemotePaused || after.ActiveShares != 0 {
		t.Fatalf("unexpected post-unbind status: %+v", after)
	}
}
