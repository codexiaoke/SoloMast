package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	outboundTimeout     = 10 * time.Second
	maxResponseBodySize = 16 << 10
	defaultResendURL    = "https://api.resend.com"
)

// ErrOutboundBlocked signals that an outbound target was rejected by SSRF validation.
var ErrOutboundBlocked = errors.New("outbound notification destination is blocked by SSRF policy")

// deliverExternal dispatches payload to the configured external transport with SSRF validation.
func deliverExternal(ctx context.Context, kind ChannelKind, cfg ChannelConfig, payload DeliveryPayload, policy OutboundPolicy) (DeliveryOutcome, error) {
	switch kind {
	case ChannelKindFeishu:
		return deliverFeishu(ctx, cfg, payload, policy)
	case ChannelKindWebhook:
		return deliverWebhook(ctx, cfg, payload, policy)
	case ChannelKindEmailResend:
		return deliverResend(ctx, cfg, payload, policy)
	case ChannelKindEmailSMTP:
		return deliverSMTP(ctx, cfg, payload, policy)
	default:
		return DeliveryOutcome{ErrorMessage: "Unsupported notification channel kind."}, errors.New("unsupported channel kind")
	}
}

func deliverFeishu(ctx context.Context, cfg ChannelConfig, payload DeliveryPayload, policy OutboundPolicy) (DeliveryOutcome, error) {
	target, err := parseSafeHTTPURL(cfg.WebhookURL, policy.AllowLoopback)
	if err != nil {
		return DeliveryOutcome{ErrorMessage: err.Error()}, err
	}

	text := fmt.Sprintf("[%s] %s", strings.ToUpper(string(payload.Severity)), payload.Title)
	if strings.TrimSpace(payload.Body) != "" {
		text += "\n" + strings.TrimSpace(payload.Body)
	}
	if payload.EventType != "" {
		text += "\n事件: " + payload.EventType
	}

	bodyMap := map[string]any{
		"msg_type": "text",
		"content": map[string]string{
			"text": text,
		},
	}
	if secret := strings.TrimSpace(cfg.SigningSecret); secret != "" {
		ts := strconv.FormatInt(payload.OccurredAt.UTC().Unix(), 10)
		// Feishu custom bot HMAC-SHA256 signs an empty message using "<timestamp>\n<secret>" as the key.
		mac := hmac.New(sha256.New, []byte(ts+"\n"+secret))
		bodyMap["timestamp"] = ts
		bodyMap["sign"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	}

	rawBody, err := json.Marshal(bodyMap)
	if err != nil {
		return DeliveryOutcome{ErrorMessage: "Failed to encode Feishu payload."}, err
	}

	outcome, err := postPinnedJSON(ctx, target, rawBody, nil, policy)
	if err != nil {
		return outcome, err
	}
	return outcome, nil
}

func deliverWebhook(ctx context.Context, cfg ChannelConfig, payload DeliveryPayload, policy OutboundPolicy) (DeliveryOutcome, error) {
	target, err := parseSafeHTTPURL(cfg.WebhookURL, policy.AllowLoopback)
	if err != nil {
		return DeliveryOutcome{ErrorMessage: err.Error()}, err
	}

	wire := map[string]any{
		"deliveryId":  payload.DeliveryID,
		"workspaceId": payload.WorkspaceID,
		"category":    string(payload.Category),
		"eventType":   payload.EventType,
		"severity":    string(payload.Severity),
		"title":       payload.Title,
		"body":        payload.Body,
		"linkPath":    payload.LinkPath,
		"occurredAt":  payload.OccurredAt.UTC().Format(time.RFC3339),
	}
	rawBody, err := json.Marshal(wire)
	if err != nil {
		return DeliveryOutcome{ErrorMessage: "Failed to encode webhook payload."}, err
	}

	headers := map[string]string{
		"X-SoloMast-Event":    payload.EventType,
		"X-SoloMast-Delivery": payload.DeliveryID,
	}
	if secret := strings.TrimSpace(cfg.SigningSecret); secret != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(rawBody)
		headers["X-SoloMast-Signature-256"] = "sha256=" + hex.EncodeToString(mac.Sum(nil))
	}

	return postPinnedJSON(ctx, target, rawBody, headers, policy)
}

func deliverResend(ctx context.Context, cfg ChannelConfig, payload DeliveryPayload, policy OutboundPolicy) (DeliveryOutcome, error) {
	base := strings.TrimRight(strings.TrimSpace(policy.ResendBaseURL), "/")
	if base == "" {
		base = defaultResendURL
	}
	target, err := parseSafeHTTPURL(base+"/emails", policy.AllowLoopback)
	if err != nil {
		return DeliveryOutcome{ErrorMessage: err.Error()}, err
	}

	text := payload.Body
	if strings.TrimSpace(text) == "" {
		text = payload.Title
	}
	wire := map[string]any{
		"from":    cfg.FromEmail,
		"to":      cfg.ToEmails,
		"subject": fmt.Sprintf("[SoloMast][%s] %s", strings.ToUpper(string(payload.Severity)), payload.Title),
		"text":    text,
	}
	rawBody, err := json.Marshal(wire)
	if err != nil {
		return DeliveryOutcome{ErrorMessage: "Failed to encode Resend payload."}, err
	}
	headers := map[string]string{
		"Authorization": "Bearer " + cfg.APIKey,
	}
	return postPinnedJSON(ctx, target, rawBody, headers, policy)
}

func deliverSMTP(ctx context.Context, cfg ChannelConfig, payload DeliveryPayload, policy OutboundPolicy) (DeliveryOutcome, error) {
	host := strings.TrimSpace(cfg.SMTPHost)
	port := cfg.SMTPPort
	if port <= 0 {
		port = 587
	}
	pinnedIP, err := resolveSafeHostIP(ctx, host, policy.AllowLoopback)
	if err != nil {
		return DeliveryOutcome{ErrorMessage: err.Error()}, err
	}
	addr := net.JoinHostPort(pinnedIP.String(), strconv.Itoa(port))

	dialer := &net.Dialer{Timeout: outboundTimeout}
	var conn net.Conn
	if cfg.SMTPUseTLS && port == 465 {
		tlsDialer := &tls.Dialer{
			NetDialer: dialer,
			Config: &tls.Config{
				ServerName: host,
				MinVersion: tls.VersionTLS12,
			},
		}
		conn, err = tlsDialer.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return DeliveryOutcome{ErrorMessage: "Failed to connect to SMTP server."}, fmt.Errorf("dial smtp: %w", err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(outboundTimeout))

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return DeliveryOutcome{ErrorMessage: "SMTP handshake failed."}, fmt.Errorf("smtp client: %w", err)
	}
	defer func() { _ = client.Close() }()

	if cfg.SMTPUseTLS && port != 465 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{
				ServerName: host,
				MinVersion: tls.VersionTLS12,
			}); err != nil {
				return DeliveryOutcome{ErrorMessage: "SMTP STARTTLS failed."}, fmt.Errorf("smtp starttls: %w", err)
			}
		}
	}

	if strings.TrimSpace(cfg.SMTPUsername) != "" {
		auth := smtp.PlainAuth("", cfg.SMTPUsername, cfg.SMTPPassword, host)
		if err := client.Auth(auth); err != nil {
			return DeliveryOutcome{ErrorMessage: "SMTP authentication failed."}, fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := client.Mail(cfg.FromEmail); err != nil {
		return DeliveryOutcome{ErrorMessage: "SMTP MAIL FROM rejected."}, fmt.Errorf("smtp mail: %w", err)
	}
	for _, rcpt := range cfg.ToEmails {
		if err := client.Rcpt(rcpt); err != nil {
			return DeliveryOutcome{ErrorMessage: "SMTP recipient rejected."}, fmt.Errorf("smtp rcpt: %w", err)
		}
	}
	wc, err := client.Data()
	if err != nil {
		return DeliveryOutcome{ErrorMessage: "SMTP DATA rejected."}, fmt.Errorf("smtp data: %w", err)
	}
	subject := sanitizeHeaderValue(fmt.Sprintf("[SoloMast][%s] %s", strings.ToUpper(string(payload.Severity)), payload.Title))
	msgBody := strings.Join([]string{
		"From: " + sanitizeHeaderValue(cfg.FromEmail),
		"To: " + sanitizeHeaderValue(strings.Join(cfg.ToEmails, ", ")),
		"Subject: " + subject,
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		payload.Body,
		"",
	}, "\r\n")
	if _, err := io.WriteString(wc, msgBody); err != nil {
		_ = wc.Close()
		return DeliveryOutcome{ErrorMessage: "Failed writing SMTP message body."}, fmt.Errorf("smtp write: %w", err)
	}
	if err := wc.Close(); err != nil {
		return DeliveryOutcome{ErrorMessage: "SMTP server rejected message body."}, fmt.Errorf("smtp close data: %w", err)
	}
	_ = client.Quit()
	return DeliveryOutcome{HTTPStatus: 250}, nil
}

func postPinnedJSON(ctx context.Context, target *url.URL, rawBody []byte, headers map[string]string, policy OutboundPolicy) (DeliveryOutcome, error) {
	host := target.Hostname()
	pinnedIP, err := resolveSafeHostIP(ctx, host, policy.AllowLoopback)
	if err != nil {
		return DeliveryOutcome{ErrorMessage: err.Error()}, err
	}
	port := target.Port()
	if port == "" {
		if target.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	pinnedAddr := net.JoinHostPort(pinnedIP.String(), port)

	dialer := &net.Dialer{Timeout: outboundTimeout}
	transport := &http.Transport{
		DialContext: func(dialCtx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(dialCtx, network, pinnedAddr)
		},
		TLSClientConfig: &tls.Config{
			ServerName: host,
			MinVersion: tls.VersionTLS12,
		},
		ForceAttemptHTTP2:     false,
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   outboundTimeout,
		ResponseHeaderTimeout: outboundTimeout,
	}
	client := &http.Client{
		Timeout:   outboundTimeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(rawBody))
	if err != nil {
		return DeliveryOutcome{ErrorMessage: "Failed to build outbound HTTP request."}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "SoloMast-Notify/1.0")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return DeliveryOutcome{ErrorMessage: "Outbound HTTP request failed."}, fmt.Errorf("outbound post: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBodySize))

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		msg := fmt.Sprintf("Endpoint returned redirect HTTP %d (redirects are disabled).", resp.StatusCode)
		return DeliveryOutcome{HTTPStatus: resp.StatusCode, ErrorMessage: msg}, errors.New(msg)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := fmt.Sprintf("Endpoint returned HTTP %d.", resp.StatusCode)
		return DeliveryOutcome{HTTPStatus: resp.StatusCode, ErrorMessage: msg}, errors.New(msg)
	}
	return DeliveryOutcome{HTTPStatus: resp.StatusCode}, nil
}

func parseSafeHTTPURL(raw string, allowLoopback bool) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	u, err := url.Parse(trimmed)
	if err != nil || u == nil {
		return nil, fmt.Errorf("%w: invalid URL", ErrOutboundBlocked)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && (!allowLoopback || scheme != "http") {
		return nil, fmt.Errorf("%w: only https URLs are permitted", ErrOutboundBlocked)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: embedded URL credentials are not allowed", ErrOutboundBlocked)
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return nil, fmt.Errorf("%w: host is required", ErrOutboundBlocked)
	}
	if ip := net.ParseIP(host); ip != nil {
		if err := validateIPAddress(ip, allowLoopback); err != nil {
			return nil, err
		}
	} else if !allowLoopback && isBlockedHostname(host) {
		return nil, fmt.Errorf("%w: hostname %q is not allowed", ErrOutboundBlocked, host)
	}
	return u, nil
}

func resolveSafeHostIP(ctx context.Context, host string, allowLoopback bool) (net.IP, error) {
	clean := strings.TrimSpace(host)
	if clean == "" {
		return nil, fmt.Errorf("%w: host is required", ErrOutboundBlocked)
	}
	if ip := net.ParseIP(clean); ip != nil {
		if err := validateIPAddress(ip, allowLoopback); err != nil {
			return nil, err
		}
		return ip, nil
	}
	if !allowLoopback && isBlockedHostname(clean) {
		return nil, fmt.Errorf("%w: hostname %q is not allowed", ErrOutboundBlocked, clean)
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, clean)
	if err != nil || len(addrs) == 0 {
		return nil, fmt.Errorf("%w: failed to resolve host", ErrOutboundBlocked)
	}
	// Reject if any resolved record points to a private/internal IP to block DNS rebinding tricks.
	for _, a := range addrs {
		if err := validateIPAddress(a.IP, allowLoopback); err != nil {
			return nil, err
		}
	}
	return addrs[0].IP, nil
}

func validateIPAddress(ip net.IP, allowLoopback bool) error {
	if ip == nil {
		return fmt.Errorf("%w: empty IP", ErrOutboundBlocked)
	}
	if ip.IsLoopback() {
		if allowLoopback {
			return nil
		}
		return fmt.Errorf("%w: loopback address is not permitted", ErrOutboundBlocked)
	}
	if ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return fmt.Errorf("%w: private or link-local address is not permitted", ErrOutboundBlocked)
	}
	if ip4 := ip.To4(); ip4 != nil {
		// Block RFC 6598 CGNAT (100.64.0.0/10) and cloud metadata ranges.
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return fmt.Errorf("%w: shared address space is not permitted", ErrOutboundBlocked)
		}
		if ip4[0] == 0 {
			return fmt.Errorf("%w: reserved address is not permitted", ErrOutboundBlocked)
		}
	}
	return nil
}

func isBlockedHostname(host string) bool {
	lower := strings.ToLower(strings.TrimSuffix(host, "."))
	return lower == "localhost" ||
		strings.HasSuffix(lower, ".localhost") ||
		strings.HasSuffix(lower, ".local") ||
		strings.HasSuffix(lower, ".internal")
}

func sanitizeHeaderValue(v string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(strings.TrimSpace(v))
}
