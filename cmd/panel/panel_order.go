package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"solomast/internal/ingress"
	"solomast/internal/platform/webspec"
)

func panelAccount(file string) (*ecdsa.PrivateKey, error) {
	der, err := os.ReadFile(file) //nolint:gosec // The systemd state directory holds only the panel account.
	if err == nil {
		return x509.ParseECPrivateKey(der)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err = x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	return key, writePanelSecret(file, der)
}

func orderPanelCertificate(ctx context.Context, host string) ([]byte, error) {
	// Check ownership of the validation port before creating an external order.
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", ":80")
	if err != nil {
		return nil, fmt.Errorf("listen for HTTP-01 on port 80: %w", err)
	}
	return withPanelChallenge(ctx, listener, host, func(ctx context.Context, serve func([]webspec.HTTPProof) error) ([]byte, error) {
		key, err := panelAccount(panelTLSDir + "/account.der")
		if err != nil {
			return nil, err
		}
		return ingress.IssuePanelCertificate(ctx, key, host, os.Getenv("SOLOMAST_PANEL_ACME_TERMS") == "1", serve)
	})
}

func withPanelChallenge(ctx context.Context, ln net.Listener, host string, issue func(context.Context, func([]webspec.HTTPProof) error) ([]byte, error)) ([]byte, error) {
	defer func() { _ = ln.Close() }()
	var server *http.Server
	done := make(chan struct{})
	defer func() {
		if server != nil {
			_ = server.Close()
			<-done
		}
	}()
	return issue(ctx, func(rows []webspec.HTTPProof) error {
		if server != nil || len(rows) != 1 || rows[0].Host != host {
			return errors.New("unexpected panel challenge")
		}
		proof := rows[0]
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || !strings.EqualFold(strings.TrimSuffix(r.Host, ":80"), host) || r.URL.Path != "/.well-known/acme-challenge/"+proof.Token {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(proof.Value))
		})
		server = &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 8192}
		server.SetKeepAlivesEnabled(false)
		go func() { defer close(done); _ = server.Serve(ln) }()
		return nil
	})
}
