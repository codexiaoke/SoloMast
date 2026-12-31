package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Installed panels must fail closed on missing credentials. Local development
// can still use the HTTP listener when no TLS settings have been provided.
func panelTLS() (*tls.Config, string, error) {
	certFile, keyFile := os.Getenv("SOLOMAST_TLS_CERT_FILE"), os.Getenv("SOLOMAST_TLS_KEY_FILE")
	entryFile := os.Getenv("SOLOMAST_SETUP_ENTRY_FILE")
	if certFile == "" && keyFile == "" && entryFile == "" {
		return nil, "", nil
	}
	if certFile == "" || keyFile == "" {
		return nil, "", errors.New("both panel certificate and private key are required")
	}
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, "", fmt.Errorf("load panel certificate: %w", err)
	}
	var entry string
	if entryFile != "" {
		data, err := os.ReadFile(entryFile) //nolint:gosec // The service manager supplies the local credential path.
		if err != nil {
			return nil, "", fmt.Errorf("read setup credential: %w", err)
		}
		entry = strings.TrimSpace(string(data))
		if len(entry) < 32 || len(entry) > 64 || strings.ContainsAny(entry, "/?# \r\n\t") {
			return nil, "", errors.New("invalid setup credential")
		}
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}
	if host := os.Getenv("SOLOMAST_PANEL_TLS_HOST"); host != "" {
		file, err := panelCertificatePath(host)
		if err != nil {
			return nil, "", err
		}
		// An IP client sends no SNI. A static certificate would bypass GetCertificate.
		cfg.Certificates = nil
		cfg.GetCertificate = panelCertificateGetter(file, host, &pair, nil)
	}
	return cfg, entry, nil
}
