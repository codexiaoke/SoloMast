package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type tofuCertificateInfo struct {
	Host           string
	Subject        string
	Issuer         string
	ValidFrom      string
	ValidTo        string
	Fingerprint256 string
}

type panelProbeResult struct {
	Reachable       bool
	UntrustedCert   bool
	NormalizedURL   string
	PanelVersion    string
	Message         string
	CertificateInfo *tofuCertificateInfo
}

func formatSHA256Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	hexStr := strings.ToUpper(hex.EncodeToString(sum[:]))
	parts := make([]string, 0, len(sum))
	for i := 0; i < len(hexStr); i += 2 {
		parts = append(parts, hexStr[i:i+2])
	}
	return strings.Join(parts, ":")
}

func normalizeFingerprint(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

func panelTLSConfig(trustedFingerprint string) *tls.Config {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if fp := normalizeFingerprint(trustedFingerprint); fp != "" {
		// TOFU pinning: skip CA chain check only to enforce exact leaf SHA-256 fingerprint match.
		tlsCfg.InsecureSkipVerify = true //nolint:gosec // G402: VerifyConnection strictly pins the user-approved SHA-256 fingerprint.
		tlsCfg.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("server presented no TLS certificate")
			}
			actual := formatSHA256Fingerprint(cs.PeerCertificates[0].Raw)
			if actual != fp {
				return fmt.Errorf("TLS certificate fingerprint mismatch: got %s, expected %s", actual, fp)
			}
			return nil
		}
	}

	return tlsCfg
}

// Only the exact HTTPS authority approved at login may use a saved leaf pin.
func savedPanelTransport(u *url.URL, cfg cliConnectionConfig) http.RoundTripper {
	fp := cfg.TrustedFingerprints[u.Host]
	if u.Scheme != "https" || fp == "" {
		return nil
	}
	return &http.Transport{Proxy: http.ProxyFromEnvironment, TLSClientConfig: panelTLSConfig(fp)}
}

func newPanelHTTPClient(trustedFingerprint string) *http.Client {
	return &http.Client{
		Timeout: 8 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig:       panelTLSConfig(trustedFingerprint),
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: 6 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func isCertVerificationErr(err error) bool {
	var unknownAuth x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	var certInvalid x509.CertificateInvalidError
	if errors.As(err, &unknownAuth) || errors.As(err, &hostErr) || errors.As(err, &certInvalid) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "x509:") || strings.Contains(msg, "certificate")
}

func inspectPeerCert(ctx context.Context, parsed *url.URL) (*tofuCertificateInfo, error) {
	host := parsed.Hostname()
	port := parsed.Port()
	if port == "" {
		port = "443"
	}
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 5 * time.Second},
		Config: &tls.Config{
			// Read-only TLS handshake solely to extract leaf fingerprint for user TOFU verification.
			InsecureSkipVerify: true, //nolint:gosec // G402: Inspection-only handshake; no credentials are transmitted.
			MinVersion:         tls.VersionTLS12,
			ServerName:         host,
		},
	}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		return nil, errors.New("unexpected non-TLS connection")
	}
	state := tlsConn.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		return nil, errors.New("server presented no certificate")
	}
	leaf := state.PeerCertificates[0]
	return &tofuCertificateInfo{
		Host:           parsed.Host,
		Subject:        leaf.Subject.String(),
		Issuer:         leaf.Issuer.String(),
		ValidFrom:      leaf.NotBefore.UTC().Format(time.RFC3339),
		ValidTo:        leaf.NotAfter.UTC().Format(time.RFC3339),
		Fingerprint256: formatSHA256Fingerprint(leaf.Raw),
	}, nil
}

func probePanel(ctx context.Context, rawURL, trustedFingerprint string) (panelProbeResult, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return panelProbeResult{}, errors.New("panel URL must use http:// or https:// with a valid host")
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	normalized := strings.TrimRight(parsed.String(), "/")

	client := newPanelHTTPClient(trustedFingerprint)
	defer client.CloseIdleConnections()

	var lastErr error
	for _, path := range []string{"/api/v1/health", "/healthz"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, normalized+path, nil)
		if err != nil {
			return panelProbeResult{}, err
		}
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req) //nolint:gosec // G704: Operator explicitly supplies the target self-hosted panel URL via CLI.
		if err != nil {
			lastErr = err
			if parsed.Scheme == "https" && trustedFingerprint == "" && isCertVerificationErr(err) {
				info, inspectErr := inspectPeerCert(ctx, parsed)
				if inspectErr != nil {
					return panelProbeResult{
						Reachable:     false,
						NormalizedURL: normalized,
						Message:       inspectErr.Error(),
					}, nil
				}
				return panelProbeResult{
					Reachable:       false,
					UntrustedCert:   true,
					NormalizedURL:   normalized,
					Message:         "server presented an untrusted or self-signed TLS certificate",
					CertificateInfo: info,
				}, nil
			}
			continue
		}

		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			var health struct {
				Version string `json:"version"`
			}
			_ = json.Unmarshal(body, &health)
			return panelProbeResult{
				Reachable:     true,
				NormalizedURL: normalized,
				PanelVersion:  strings.TrimSpace(health.Version),
				Message:       "SoloMast panel is reachable",
			}, nil
		}
		if resp.StatusCode == http.StatusNotFound {
			continue
		}
		return panelProbeResult{
			Reachable:     false,
			NormalizedURL: normalized,
			Message:       fmt.Sprintf("panel returned HTTP %d on %s", resp.StatusCode, path),
		}, nil
	}

	msg := "unable to reach SoloMast panel"
	if lastErr != nil {
		msg = lastErr.Error()
	}
	return panelProbeResult{
		Reachable:     false,
		NormalizedURL: normalized,
		Message:       msg,
	}, nil
}
