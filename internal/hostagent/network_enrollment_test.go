package hostagent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

func TestPrivateRequestExpiryAndRole(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		s := NewLocalControlServer(nil, NewPolicyStore(PolicySnapshot{}), "", dir, "test", HostRoleClientOnly)
		defer s.stopShares()
		s.SetInitialPanelURL("https://panel.test")
		h := s.Handler()
		pending := func() *networkRequest {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.pendingMesh
		}
		request := func(code int) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "POST", "/v1/networks/request", nil))
			if w.Code != code {
				t.Fatal("unexpected request result", w.Code)
			}
			if code != 201 {
				return
			}
			var info NetworkRequestCode
			if json.Unmarshal(w.Body.Bytes(), &info) != nil || info.Code != crypto.HashToken(pending().token) || strings.Contains(w.Body.String(), pending().token) {
				t.Fatal("device request leaked its bearer")
			}
		}
		request(403)
		previewRequest(t, h, "POST", "/v1/mode", `{"role":"dev_channel"}`, 200)
		request(201)
		time.Sleep(11 * time.Minute)
		synctest.Wait()
		if pending() != nil {
			t.Fatal("expired bearer was retained")
		}
		request(201)
		previewRequest(t, h, "POST", "/v1/mode", `{"panelUrl":"https://new.test"}`, 200)
		if pending() != nil {
			t.Fatal("request survived change of panel")
		}
		request(201)
		previewRequest(t, h, "POST", "/v1/emergency/unbind", "", 200)
		if pending() != nil {
			t.Fatal("request survived emergency unbind")
		}
	})
}

func TestNetworkProofConfinedToPanel(t *testing.T) {
	for _, addr := range []string{"http://panel.test", "https://user@panel.test", "https://panel.test/other", "https://panel.test?x=1", "http://192.168.1.1", "file:///tmp/anything"} {
		if _, ok := panelAddress(addr); ok {
			t.Fatal("unexpected panel authority", addr)
		}
	}
	var followed, received atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed.Store(true) }))
	defer target.Close()
	panel := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Store(true)
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer panel.Close()
	s := NewLocalControlServer(nil, NewPolicyStore(PolicySnapshot{}), "", t.TempDir(), "test", HostRoleDevChannel)
	defer s.stopShares()
	s.SetInitialPanelURL(panel.URL)
	s.SetPanelPinLookup(func(string) string { return "wrong-pin" })
	h := s.Handler()
	previewRequest(t, h, "POST", "/v1/networks/request", "", 201)
	body := `{"invitation":"` + id.NewWorkspace().String() + "." + id.NewNetworkMember() + `","port":4205}`
	previewRequest(t, h, "POST", "/v1/networks/inspect", body, 409)
	if received.Load() {
		t.Fatal("accepted the wrong panel fingerprint")
	}
	s.SetPanelPinLookup(func(string) string { return crypto.LeafFingerprint(panel.Certificate().Raw) })
	previewRequest(t, h, "POST", "/v1/networks/inspect", body, 409)
	if !received.Load() || followed.Load() {
		t.Fatal("proof sent beyond the approved authority")
	}
}
