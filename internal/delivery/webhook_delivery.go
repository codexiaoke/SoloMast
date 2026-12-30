package delivery

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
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
	"unicode"

	"solomast/internal/platform/redact"
)

const webhookResponseLimit = 4096

var errWebhookURL = errors.New("invalid webhook URL")

// ValidateWebhookURL checks the URL syntax without resolving a destination.
// Delivery revalidates the destination against the current outbound policy.
func ValidateWebhookURL(raw string) (*url.URL, error) {
	return parseWebhookURL(raw, false)
}

func parseWebhookURL(raw string, allowTestHTTP bool) (*url.URL, error) {
	if len(raw) > 4096 || strings.Contains(raw, "#") {
		return nil, errWebhookURL
	}
	decoded, err := url.PathUnescape(raw)
	if err != nil || strings.Contains(decoded, `\`) || strings.IndexFunc(decoded, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) >= 0 {
		return nil, errWebhookURL
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host == "" || strings.HasSuffix(u.Host, ":") ||
		strings.HasPrefix(u.Host, "[") != strings.Contains(u.Hostname(), ":") ||
		u.Scheme != "https" && (u.Scheme != "http" || !allowTestHTTP) {
		return nil, errWebhookURL
	}
	if _, err := remoteHost(u.Hostname()); err != nil {
		return nil, errWebhookURL
	}
	if u.Port() != "" {
		if port, err := strconv.Atoi(u.Port()); err != nil || port < 1 || port > 65535 {
			return nil, errWebhookURL
		}
	}
	return u, nil
}

// RedactedWebhookURL keeps receiver query credentials out of management responses.
func RedactedWebhookURL(raw string) string {
	endpoint, _, _ := strings.Cut(raw, "?")
	return endpoint
}

// SignWebhookPayload signs the exact request bytes, including whitespace.
func SignWebhookPayload(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// VerifyWebhookSignature requires a configured secret and a constant-time MAC comparison.
func VerifyWebhookSignature(secret string, payload []byte, signature string) bool {
	return secret != "" && hmac.Equal([]byte(SignWebhookPayload(secret, payload)), []byte(signature))
}

// WebhookDeliveryRequest carries transient credentials for a single attempt.
type WebhookDeliveryRequest struct {
	DeliveryID, EventType string
	TargetURL, Secret     string `json:"-"`
	Payload               []byte `json:"-"`
	Timeout               time.Duration
	Policy                OutboundPolicy `json:"-"`
}

// String keeps endpoint tokens and payloads out of logs.
func (WebhookDeliveryRequest) String() string { return "[redacted webhook request]" }

// GoString also protects diagnostic Go syntax.
func (r WebhookDeliveryRequest) GoString() string { return r.String() }

// WebhookDeliveryOutcome preserves the original HTTP status, even for redirects.
type WebhookDeliveryOutcome struct {
	StatusCode      int
	Success         bool
	ResponseSummary string
	Truncated       bool
	Duration        time.Duration
}

// WebhookDeliverer resolves and pins a fresh destination for every attempt.
// Its zero value uses the system resolver and trust store.
type WebhookDeliverer struct {
	lookup func(context.Context, string) ([]netip.Addr, error)
	admit  func(context.Context) error
}

func (d WebhookDeliverer) transport(ctx context.Context, u *url.URL, policy OutboundPolicy, timeout time.Duration) (*http.Transport, error) {
	port := 443
	if u.Scheme == "http" {
		port = 80
	}
	if u.Port() != "" {
		port, _ = strconv.Atoi(u.Port())
	}
	ips, err := ValidateOutboundHost(ctx, u.Hostname(), port, policy, d.lookup)
	if err != nil {
		return nil, err
	}
	// Neither a trusted private host nor a public answer can enable test-only transport.
	if u.Scheme == "http" || policy.TestCAFile != "" {
		for _, ip := range ips {
			if !policy.AllowLoopbackForTest || !ip.IsLoopback() {
				return nil, errors.New("webhook test transport restricted to loopback")
			}
		}
	}
	config := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.Hostname()}
	if policy.TestCAFile != "" {
		if !filepath.IsAbs(policy.TestCAFile) {
			return nil, errors.New("absolute webhook test CA path required")
		}
		pem, err := os.ReadFile(filepath.Clean(policy.TestCAFile))
		config.RootCAs = x509.NewCertPool()
		if err != nil || !config.RootCAs.AppendCertsFromPEM(pem) {
			return nil, errors.New("invalid webhook test CA")
		}
	}
	endpoint := net.JoinHostPort(ips[0].String(), strconv.Itoa(port))
	return &http.Transport{
		// Keep the original Host and TLS identity but never resolve it again or use a proxy.
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", endpoint)
		},
		TLSClientConfig: config, DisableKeepAlives: true, DisableCompression: true,
		TLSHandshakeTimeout: timeout, ResponseHeaderTimeout: timeout, MaxResponseHeaderBytes: 32 << 10,
	}, nil
}

// Deliver treats HTTP rejections as completed attempts with Success=false.
// Errors indicate an invalid request or an incomplete exchange.
func (d WebhookDeliverer) Deliver(ctx context.Context, r WebhookDeliveryRequest) (out WebhookDeliveryOutcome, err error) {
	start := time.Now()
	defer func() { out.Duration = time.Since(start) }()
	if r.Timeout <= 0 {
		r.Timeout = 10 * time.Second
	}
	timeout := min(r.Timeout, 30*time.Second)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	u, err := parseWebhookURL(r.TargetURL, r.Policy.AllowLoopbackForTest)
	if err != nil {
		return out, err
	}
	if strings.TrimSpace(r.EventType) == "" || strings.TrimSpace(r.DeliveryID) == "" ||
		strings.IndexFunc(r.EventType, unicode.IsControl) >= 0 || strings.IndexFunc(r.DeliveryID, unicode.IsControl) >= 0 {
		return out, errors.New("invalid webhook event or delivery ID")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(r.Payload))
	if err != nil {
		return out, errWebhookURL
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "SoloMast-Webhook/1.0")
	req.Header.Set("X-SoloMast-Event", r.EventType)
	req.Header.Set("X-SoloMast-Delivery", r.DeliveryID)
	if r.Secret != "" {
		req.Header.Set("X-SoloMast-Signature-256", SignWebhookPayload(r.Secret, r.Payload))
	}
	tr, err := d.transport(ctx, u, r.Policy, timeout)
	if err != nil {
		return out, err
	}
	client := &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	// Resolve and pin before reauthorization. The short admission transaction ends before any HTTP I/O.
	if d.admit != nil {
		if err = d.admit(ctx); err != nil {
			return out, err
		}
	}
	res, err := client.Do(req)
	if err != nil {
		// url.Error can include credentials embedded in the destination path or query.
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		return out, errors.New("webhook connection failed")
	}
	defer func() { _ = res.Body.Close() }()
	out.StatusCode = res.StatusCode
	body, err := io.ReadAll(io.LimitReader(res.Body, webhookResponseLimit+1))
	if err != nil {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		return out, errors.New("incomplete webhook response")
	}
	out.Success = res.StatusCode >= 200 && res.StatusCode < 300
	out.Truncated = len(body) > webhookResponseLimit
	out.ResponseSummary = webhookSummary(body, u, r)
	return out, nil
}

func webhookSummary(body []byte, u *url.URL, r WebhookDeliveryRequest) string {
	// A credential can straddle the read boundary and evade whole-value redaction.
	if len(body) > webhookResponseLimit {
		return "[TRUNCATED]"
	}
	summary := string(body)
	if redact.IsSensitiveKey(strings.ReplaceAll(summary, "-", "_")) || strings.Contains(summary, "sha256=") ||
		strings.Contains(strings.ToLower(summary), "bearer ") || r.Secret != "" && strings.Contains(summary, r.Secret) ||
		len(r.Payload) > 0 && bytes.Contains(body, r.Payload) {
		return "[REDACTED]"
	}
	// Receivers may echo a single raw or decoded credential from the request URI.
	for part := range strings.SplitSeq(u.EscapedPath(), "/") {
		decoded, _ := url.PathUnescape(part)
		if part != "" && (strings.Contains(summary, part) || strings.Contains(summary, decoded)) {
			return "[REDACTED]"
		}
	}
	for pair := range strings.SplitSeq(u.RawQuery, "&") {
		value := pair
		if _, v, ok := strings.Cut(pair, "="); ok {
			value = v
		}
		decoded, _ := url.QueryUnescape(value)
		if value != "" && (strings.Contains(summary, value) || strings.Contains(summary, decoded)) {
			return "[REDACTED]"
		}
	}
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) || r == unicode.ReplacementChar {
			return ' '
		}
		return r
	}, summary)
}
