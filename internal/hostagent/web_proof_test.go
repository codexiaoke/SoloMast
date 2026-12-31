package hostagent

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"solomast/internal/platform/webspec"
)

func TestWaitForHTTPProofs(t *testing.T) {
	t.Parallel()
	proof := webspec.HTTPProof{Host: "demo.example.com", Token: "abcdefghijklmnop", Value: "abcdefghijklmnop.abcdefghijklmnop"}
	plan := webspec.Plan{
		Gateway: webspec.Spec{Port: 80, Engine: "openresty"},
		Spec:    webspec.Spec{TLS: "acme", Hosts: []string{proof.Host}},
		Proofs:  []webspec.HTTPProof{proof},
	}
	data, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	var attempts atomic.Int32
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != proof.Host || r.URL.Path != "/.well-known/acme-challenge/"+proof.Token {
			t.Error("wrong challenge request")
		}
		switch attempts.Add(1) {
		case 1, 5:
			http.Redirect(w, r, "https://demo.example.com/", http.StatusPermanentRedirect)
		case 2:
			_, _ = w.Write([]byte(proof.Value + "extra"))
		default:
			_, _ = w.Write([]byte(proof.Value))
		}
	}))
	defer gateway.Close()
	transport := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "127.0.0.1:80" {
			t.Errorf("unexpected destination %s", addr)
		}
		return (&net.Dialer{}).DialContext(ctx, network, gateway.Listener.Addr().String())
	}}
	if err := waitForHTTPProofs(t.Context(), data, true, transport); err != nil || attempts.Load() != 3 {
		t.Fatalf("reported ready before serving the exact proof: attempts=%d, err=%v", attempts.Load(), err)
	}
	if err := waitForHTTPProofs(t.Context(), data, false, transport); err != nil || attempts.Load() != 5 {
		t.Fatalf("reported cleanup before the old proof disappeared: attempts=%d, err=%v", attempts.Load(), err)
	}
	plan.Proofs[0].Token = "../other"
	data, _ = json.Marshal(plan)
	if waitForHTTPProofs(t.Context(), data, false, transport) == nil || attempts.Load() != 5 {
		t.Fatal("invalid challenge reached the gateway")
	}
}
