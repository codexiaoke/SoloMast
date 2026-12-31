package hostagent

import (
	"encoding/json"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"solomast/internal/platform/meshspec"
)

func TestTunnelPreflight(t *testing.T) {
	dir := t.TempDir()
	g := testGrant(t)
	s := NewLocalControlServer(nil, NewPolicyStore(PolicySnapshot{}), "", dir, "test", HostRoleDevChannel)
	s.SetInitialPanelURL(g.PanelURL)
	h := s.Handler()
	path := "/v1/networks/" + g.InstanceID + "/check"
	expect := func(body string, want meshspec.TunnelStatus) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "POST", path, strings.NewReader(body)))
		if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"status":"`+string(want)+`"}` {
			t.Fatalf("want %s, got %d %q", want, w.Code, w.Body.String())
		}
	}
	expect("", meshspec.TunnelInvalid)
	saveMeshGrant(t, dir, g)
	expect("", meshspec.TunnelDenied)
	g.AllowTun = true
	saveMeshGrant(t, dir, g)
	expect(`{"p2p":true}`, meshspec.TunnelNoSTUN)
	for _, body := range []string{`{"tun":true}`, `{"address":"10.0.0.1"}`, `{}{}`, `{"p2p":"yes"}`} {
		previewRequest(t, h, "POST", path, body, 400)
	}
	if len(s.shares) != 0 {
		t.Fatal("preflight reserved a share")
	}
	s.shares["other"] = LocalShare{ID: "other", tun: true, VirtualAddress: "10.65.0.8/24"}
	expect("", meshspec.TunnelBusy)
	delete(s.shares, "other")
	s.shares[g.InstanceID] = g.share()
	expect("", meshspec.TunnelBusy)
	if len(s.shares) != 1 || s.shares[g.InstanceID].tun {
		t.Fatal("preflight changed an active share")
	}
	g.ValidUntil = time.Now().Add(-time.Second)
	saveMeshGrant(t, dir, g)
	expect("", meshspec.TunnelExpired)
	s.SetInitialPanelURL("https://other.test")
	expect("", meshspec.TunnelInvalid)
	s.hostRole = HostRoleClientOnly
	expect("", meshspec.TunnelDisabled)
}

func TestTunnelCheckProtocol(t *testing.T) {
	g := testGrant(t)
	for _, tc := range []struct {
		wire string
		want meshspec.TunnelStatus
	}{
		{`"ready"`, meshspec.TunnelReady},
		{`"localApprovalMissing"`, meshspec.TunnelNoApproval},
		{`"utun5"`, meshspec.TunnelRejected},
		{`"private diagnostic"`, meshspec.TunnelRejected},
		{"", meshspec.TunnelRejected},
	} {
		client, server := net.Pipe()
		_ = server.SetDeadline(time.Now().Add(3 * time.Second))
		done := make(chan meshspec.TunnelStatus, 1)
		go func() { done <- checkTunnelLease(client, g, true) }()
		var raw json.RawMessage
		if err := json.NewDecoder(server).Decode(&raw); err != nil {
			t.Fatal(err)
		}
		var check meshspec.TunnelCheck
		var legacy meshspec.TunnelRequest
		if json.Unmarshal(raw, &check) != nil || check.Check != meshspec.Grant(g).Request(true) || strings.Contains(string(raw), g.Credential) || json.Unmarshal(raw, &legacy) != nil || legacy.Instance != "" {
			t.Fatal("preflight could be interpreted as a lease or leaked the credential")
		}
		if tc.wire != "" {
			_, _ = server.Write([]byte(tc.wire))
		}
		_ = server.Close()
		if got := <-done; got != tc.want {
			t.Fatalf("got status %q, want %q", got, tc.want)
		}
	}
}
