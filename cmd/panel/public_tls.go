package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/ingress"
	ingresspg "solomast/internal/ingress/pgstore"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/platform/webspec"
)

const panelTLSDir = "/var/lib/solomast-panel-tls"

func panelCertificatePath(host string) (string, error) {
	if !webspec.PublicHTTPHost(host) {
		return "", errors.New("invalid public panel host")
	}
	return filepath.Join(panelTLSDir, host+".pem"), nil
}

func verifiedPanelPair(host string, pem []byte, roots *x509.CertPool) (*tls.Certificate, error) {
	pair, err := tls.X509KeyPair(pem, pem)
	if err != nil {
		return nil, err
	}
	if pair.Leaf == nil || pair.Leaf.IsCA {
		return nil, errors.New("expected a server certificate")
	}
	intermediates := x509.NewCertPool()
	for _, der := range pair.Certificate[1:] {
		c, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, err
		}
		intermediates.AddCert(c)
	}
	if _, err := pair.Leaf.Verify(x509.VerifyOptions{DNSName: host, Roots: roots, Intermediates: intermediates}); err != nil {
		return nil, err
	}
	return &pair, nil
}

func panelCertificateGetter(file, host string, local *tls.Certificate, roots *x509.CertPool) func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	var mu sync.Mutex
	var loaded os.FileInfo
	current := local
	return func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		if hello.ServerName == "localhost" {
			return local, nil
		}
		// The timer renames a complete pair. Concurrent handshakes keep the last verified pair.
		mu.Lock()
		defer mu.Unlock()
		info, err := os.Stat(file)
		if err == nil && (loaded == nil || !os.SameFile(loaded, info) || loaded.ModTime() != info.ModTime()) {
			raw, err := os.ReadFile(file) //nolint:gosec // The installer fixes the directory and validates the host.
			if err == nil {
				if pair, e := verifiedPanelPair(host, raw, roots); e == nil {
					current, loaded = pair, info
				}
			}
		}
		return current, nil
	}
}

func writePanelSecret(path string, data []byte) error {
	out, err := os.CreateTemp(filepath.Dir(path), ".panel-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(out.Name()) }()
	_, err = out.Write(data)
	if err = errors.Join(err, out.Close()); err != nil {
		return err
	}
	return os.Rename(out.Name(), path)
}

func publishPanelCertificate(file, host string, bundle []byte, roots *x509.CertPool) error {
	if _, err := verifiedPanelPair(host, bundle, roots); err != nil {
		return fmt.Errorf("verify panel certificate: %w", err)
	}
	if old, err := os.ReadFile(file); err == nil && bytes.Equal(old, bundle) { //nolint:gosec // The destination is derived from a validated host.
		return nil
	}
	return writePanelSecret(file, bundle)
}

func panelCertificateCurrent(file, host string) bool {
	old, err := os.ReadFile(file) //nolint:gosec // The path is derived from the configured public host.
	if err != nil {
		return false
	}
	pair, err := verifiedPanelPair(host, old, nil)
	return err == nil && !panelRenewalDue(pair.Leaf, time.Now())
}

func updatePanelCertificate(parent context.Context) error {
	host, source := os.Getenv("SOLOMAST_PANEL_TLS_HOST"), os.Getenv("SOLOMAST_PANEL_TLS_SOURCE")
	file, err := panelCertificatePath(host)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, 150*time.Second)
	defer cancel()
	if source == "auto" {
		if os.Getenv("SOLOMAST_PANEL_ACME_TERMS") != "1" {
			return errors.New("subscriber agreement not confirmed")
		}
		if panelCertificateCurrent(file, host) {
			return nil
		}
		return refreshAutoPanel(ctx, file, host, ":80", panelGatewaySocket)
	}
	bundle, err := managedPanelCertificate(ctx, source)
	if err != nil {
		return err
	}
	return publishPanelCertificate(file, host, bundle, nil)
}

func panelRenewalDue(cert *x509.Certificate, now time.Time) bool {
	return !now.Before(cert.NotAfter.Add(-cert.NotAfter.Sub(cert.NotBefore) / 3))
}

func suggestPanelCertificate(parent context.Context, host string) error {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	pool, err := pgdb.Open(ctx, os.Getenv("SOLOMAST_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	cfg, err := accesspg.New(pool).GetSystemSettings(ctx)
	if err != nil {
		return err
	}
	s := ingress.Service{Store: &ingresspg.Store{Pool: pool}}
	key, err := s.SuggestPanelCertificate(ctx, cfg.DefaultWorkspaceID, host)
	if err != nil || key == "" {
		return err
	}
	fmt.Printf("%s/%s\n", cfg.DefaultWorkspaceID.String(), key)
	return nil
}

func managedPanelCertificate(ctx context.Context, source string) ([]byte, error) {
	space, key, ok := strings.Cut(source, "/")
	ws, err := id.ParseWorkspace(space)
	if !ok || err != nil || !id.ValidHosting(key) {
		return nil, errors.New("expected workspace ID and certificate ID")
	}
	cipher, err := loadEnvelopeCipher(newLogger())
	if err != nil {
		return nil, err
	}
	pool, err := pgdb.Open(ctx, os.Getenv("SOLOMAST_DATABASE_URL"))
	if err != nil {
		return nil, err
	}
	defer pool.Close()
	s := ingress.Service{Cipher: cipher, Store: &ingresspg.Store{Pool: pool}}
	return s.PanelCertificate(ctx, ws, key)
}
