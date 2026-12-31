package crypto

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// LeafFingerprint returns the colon-delimited SHA-256 used by CLI and desktop pinning.
func LeafFingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	hexStr := strings.ToUpper(hex.EncodeToString(sum[:]))
	parts := make([]string, 0, len(sum))
	for i := 0; i < len(hexStr); i += 2 {
		parts = append(parts, hexStr[i:i+2])
	}
	return strings.Join(parts, ":")
}

// PanelTLSConfig applies an explicit per-authority pin or normal system trust.
func PanelTLSConfig(trustedFingerprint string) *tls.Config {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if fp := strings.ToUpper(strings.TrimSpace(trustedFingerprint)); fp != "" {
		// TOFU pinning: skip CA chain check only to enforce exact leaf SHA-256 fingerprint match.
		tlsCfg.InsecureSkipVerify = true //nolint:gosec // G402: VerifyConnection strictly pins the user-approved SHA-256 fingerprint.
		tlsCfg.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("server presented no TLS certificate")
			}
			actual := LeafFingerprint(cs.PeerCertificates[0].Raw)
			if actual != fp {
				return fmt.Errorf("TLS certificate fingerprint mismatch: got %s, expected %s", actual, fp)
			}
			return nil
		}
	}

	return tlsCfg
}
