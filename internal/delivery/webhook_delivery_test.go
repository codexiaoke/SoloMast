package delivery

import (
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestWebhookSignature(t *testing.T) {
	t.Parallel()
	// RFC 4231 case 2 fixes both the digest and the wire encoding independently.
	payload := []byte("what do ya want for nothing?")
	const signature = "sha256=5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"
	if SignWebhookPayload("Jefe", payload) != signature || !VerifyWebhookSignature("Jefe", payload, signature) {
		t.Fatal("unexpected HMAC")
	}
	for _, invalid := range []string{"", signature[7:], signature + " ", strings.ToUpper(signature), signature[:70] + "0"} {
		if VerifyWebhookSignature("Jefe", payload, invalid) {
			t.Errorf("accepted %q", invalid)
		}
	}
	if VerifyWebhookSignature("Jefe", append(payload, '\n'), signature) || VerifyWebhookSignature("other", payload, signature) ||
		VerifyWebhookSignature("", payload, SignWebhookPayload("", payload)) {
		t.Error("accepted a modified message or a missing or different key")
	}
}

func TestValidateWebhookURL(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"https://hooks.example.com/test?x=1&y=2", "https://[2001:db8::23]:8888/例子"} {
		if u, err := ValidateWebhookURL(raw); err != nil || u.Hostname() == "" {
			t.Errorf("rejected %q: %v", raw, err)
		}
	}
	for _, raw := range []string{"", "http://127.0.0.1/", "ftp://example.org", "https:///nohost", "//example.org",
		"https://secret@example.org/", "https://user:secret@example.org/", "https://@example.org", "https://example.org/#frag",
		"https://example.org:0", "https://example.org:65536", "https://example.org:", "https://example.org/a b",
		"https://example.org/\r\n", "https://example.org/%0a", "https://example.org?q=%0d", "https://example.org/\u3000",
		"https://127.1/", "https://[::1%25en0]/", "https://[example.com]/", "https://example.org\\@localhost"} {
		if u, err := ValidateWebhookURL(raw); u != nil || err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("unsafe URL %q: %v", raw, err)
		}
	}
}

func TestWebhookTLSDelivery(t *testing.T) {
	t.Parallel()
	payload := []byte("{\"ref\":\"refs/heads/main\"}\n")
	wantHeaders := map[string]string{
		"Content-Type": "application/json", "User-Agent": "SoloMast-Webhook/1.0",
		"X-SoloMast-Event": "push", "X-SoloMast-Delivery": "delivery-1",
		"X-SoloMast-Signature-256": SignWebhookPayload("shared-key", payload),
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost || req.RequestURI != "/event?key=opaque" || req.TLS.ServerName != "example.com" ||
			!strings.HasPrefix(req.Host, "example.com:") {
			t.Errorf("wrong destination or TLS identity: %v %v %v", req.Method, req.Host, req.TLS.ServerName)
		}
		for k, v := range wantHeaders {
			if got := req.Header.Get(k); got != v {
				t.Errorf("%s = %q, want %q", k, got, v)
			}
		}
		got, err := io.ReadAll(req.Body)
		if err != nil || !cmp.Equal(got, payload) {
			t.Errorf("payload %q: %v", got, err)
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, strings.Repeat("x", 1<<20))
	}))
	defer server.Close()
	ca := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	var lookups atomic.Int32
	d := WebhookDeliverer{lookup: func(_ context.Context, host string) ([]netip.Addr, error) {
		if host != "example.com" || lookups.Add(1) != 1 {
			return nil, errors.New("unexpected lookup")
		}
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}}
	r := WebhookDeliveryRequest{EventType: "push", DeliveryID: "delivery-1", Secret: "shared-key", Payload: payload,
		TargetURL: strings.Replace(server.URL, "127.0.0.1", "example.com", 1) + "/event?key=opaque",
		Policy:    OutboundPolicy{AllowLoopbackForTest: true, TestCAFile: ca}}
	out, err := d.Deliver(t.Context(), r)
	if err != nil || !out.Success || out.StatusCode != 202 || !out.Truncated || out.Duration <= 0 ||
		out.ResponseSummary != "[TRUNCATED]" || lookups.Load() != 1 {
		t.Fatalf("delivery %+v: %v", out, err)
	}
	r.Policy.TestCAFile = ""
	r.TargetURL = server.URL + "/event?key=opaque"
	if _, err := d.Deliver(t.Context(), r); err == nil || strings.Contains(err.Error(), "opaque") {
		t.Errorf("untrusted TLS or sensitive diagnostic: %v", err)
	}
	if strings.Contains(fmt.Sprintf("%+v %#v", r, &r), "shared-key") {
		t.Error("request leaked a credential")
	}
}

func TestWebhookOutboundPolicy(t *testing.T) {
	t.Parallel()
	d := WebhookDeliverer{lookup: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("169.254.169.254")}, nil
	}}
	for _, host := range []string{"127.0.0.1", "[::1]", "[::ffff:127.0.0.1]", "10.0.0.1", "192.168.1.2", "172.16.0.1",
		"169.254.169.254", "168.63.129.16", "[fd00::1]", "mixed.example"} {
		r := WebhookDeliveryRequest{EventType: "push", DeliveryID: "d", TargetURL: "https://" + host + "/"}
		if _, err := d.Deliver(t.Context(), r); err == nil || !strings.Contains(err.Error(), "outbound policy") {
			t.Errorf("expected rejection before connection for %s: %v", host, err)
		}
	}
	r := WebhookDeliveryRequest{EventType: "push", DeliveryID: "d", TargetURL: "http://8.8.8.8/",
		Policy: OutboundPolicy{AllowLoopbackForTest: true}}
	if _, err := d.Deliver(t.Context(), r); err == nil || !strings.Contains(err.Error(), "loopback") {
		t.Errorf("test HTTP enabled outside loopback: %v", err)
	}
}

func TestWebhookRejectsRedirectsAndRedactsDiagnostics(t *testing.T) {
	t.Parallel()
	var followed atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed.Store(true) }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-SoloMast-Signature-256") != "" {
			t.Error("unexpected signature")
		}
		w.Header().Set("Location", target.URL)
		w.WriteHeader(http.StatusFound)
		_, _ = io.WriteString(w, `{"api-key":"sensitive"}`)
	}))
	defer server.Close()
	r := WebhookDeliveryRequest{EventType: "push", DeliveryID: "d", TargetURL: server.URL, Policy: OutboundPolicy{AllowLoopbackForTest: true}}
	out, err := (WebhookDeliverer{}).Deliver(t.Context(), r)
	if err != nil || out.Success || out.StatusCode != 302 || followed.Load() || out.ResponseSummary != "[REDACTED]" {
		t.Fatalf("redirect outcome %+v: %v", out, err)
	}
}

func TestWebhookTimeout(t *testing.T) {
	t.Parallel()
	canceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
		close(canceled)
	}))
	defer server.Close()
	r := WebhookDeliveryRequest{EventType: "push", DeliveryID: "d", TargetURL: server.URL, Timeout: 200 * time.Millisecond,
		Policy: OutboundPolicy{AllowLoopbackForTest: true}}
	out, err := (WebhookDeliverer{}).Deliver(t.Context(), r)
	if !errors.Is(err, context.DeadlineExceeded) || out.Success || out.StatusCode != 200 {
		t.Fatalf("timeout %+v: %v", out, err)
	}
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout did not cancel the request")
	}
	d := WebhookDeliverer{lookup: func(ctx context.Context, _ string) ([]netip.Addr, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	r.TargetURL = "https://example.com"
	if _, err = d.Deliver(t.Context(), r); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("DNS timeout: %v", err)
	}
}

func TestWebhookRejectionSummaries(t *testing.T) {
	t.Parallel()
	payload := strings.Repeat("p", 8192)
	for _, tc := range []struct{ body, want string }{
		{"try again\r\nsoon", "try again  soon"},
		{"rejected shared-key", "[REDACTED]"},
		{"Bearer abc", "[REDACTED]"},
		{"invalid opaque+key", "[REDACTED]"},
		{"invalid opaque%2Bkey", "[REDACTED]"},
		{"invalid /opaque-path", "[REDACTED]"},
		{payload, "[TRUNCATED]"},
		{strings.Repeat("x", webhookResponseLimit-4) + "shared-key", "[TRUNCATED]"},
		{strings.Repeat("x", webhookResponseLimit), strings.Repeat("x", webhookResponseLimit)},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, tc.body)
		}))
		r := WebhookDeliveryRequest{EventType: "push", DeliveryID: "d", TargetURL: server.URL + "/opaque-path?k=opaque%2Bkey",
			Secret: "shared-key", Payload: []byte(payload), Policy: OutboundPolicy{AllowLoopbackForTest: true}}
		out, err := (WebhookDeliverer{}).Deliver(t.Context(), r)
		server.Close()
		if err != nil || out.StatusCode != 503 || out.Success || out.ResponseSummary != tc.want {
			t.Errorf("rejection outcome %+v: %v", out, err)
		}
	}
}
