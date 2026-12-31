package hostagent

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func previewRequest(t *testing.T, h http.Handler, method, path, body string, want int) LocalShare {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body)))
	if w.Code != want {
		t.Fatalf("%s %s: got %d (%s), want %d", method, path, w.Code, w.Body.String(), want)
	}
	var share LocalShare
	if err := json.Unmarshal(w.Body.Bytes(), &share); err != nil {
		t.Fatal(err)
	}
	return share
}

func TestPreviewNeverInventsAnAddress(t *testing.T) {
	ctl := NewLocalControlServer(nil, NewPolicyStore(PolicySnapshot{}), "", t.TempDir(), "test", HostRoleDevChannel)
	ctl.SetInitialPanelURL("https://panel.test")
	share := previewRequest(t, ctl.Handler(), "POST", "/v1/previews", `{"port":5173,"ttlMinutes":10080}`, 201)
	if share.PublicURL != nil {
		t.Errorf("local preview advertised %v", *share.PublicURL)
	}
	if share.ExpiresAt == nil {
		t.Fatal("missing expiry")
	}
	end, err := time.Parse(time.RFC3339, *share.ExpiresAt)
	if err != nil || time.Until(end) < 167*time.Hour {
		t.Errorf("seven day preview truncated: %v", end)
	}
	previewRequest(t, ctl.Handler(), "DELETE", "/v1/shares/"+share.ID, "", 200)
	for _, ttl := range []int{-1, 0, 10081} {
		previewRequest(t, ctl.Handler(), "POST", "/v1/previews", fmt.Sprintf(`{"port":5173,"ttlMinutes":%d}`, ttl), 400)
	}
}

func TestPreviewsExpireWithoutStatusPoll(t *testing.T) {
	state := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		ctl := NewLocalControlServer(nil, NewPolicyStore(PolicySnapshot{}), "", state, "test", HostRoleDevChannel)
		h := ctl.Handler()
		a := previewRequest(t, h, "POST", "/v1/previews", `{"port":5173,"ttlMinutes":5}`, 201)
		b := previewRequest(t, h, "POST", "/v1/previews", `{"port":5180,"ttlMinutes":10}`, 201)
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		ctl.mu.Lock()
		_, aliveA := ctl.shares[a.ID]
		_, aliveB := ctl.shares[b.ID]
		ctl.mu.Unlock()
		if aliveA || !aliveB {
			t.Errorf("after expiry: %t, %t", aliveA, aliveB)
		}
		previewRequest(t, h, "POST", "/v1/emergency/unbind", "", 200)
	})
}

func TestLocalRegistrationPreservesClientOnly(t *testing.T) {
	ctl := NewLocalControlServer(nil, NewPolicyStore(PolicySnapshot{}), "", t.TempDir(), "test", HostRoleClientOnly)
	defer ctl.stopShares()
	ctl.SetInitialPanelURL("https://first.test")
	h := ctl.Handler()
	previewRequest(t, h, "POST", "/v1/previews", `{"port":5173}`, 201)
	if status := ctl.snapshotStatus(); status.HostRole != HostRoleClientOnly || status.ActiveShares != 1 {
		t.Fatalf("a local record changed the host identity: %s, %d shares", status.HostRole, status.ActiveShares)
	}
	previewRequest(t, h, "POST", "/v1/mode", `{"panelUrl":"https://next.test"}`, 200)
	if status := ctl.snapshotStatus(); status.ActiveShares != 0 {
		t.Fatal("the old panel's record survived a panel change")
	}
}
