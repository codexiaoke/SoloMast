package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"solomast/internal/platform/webspec"
)

func panelTestPair(t *testing.T, names []string, from, until time.Time) ([]byte, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: names, NotBefore: from, NotAfter: until}
	der, err := x509.CreateCertificate(rand.Reader, c, c, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(cert)
	return append(cert, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: raw})...), roots
}

func TestPublicPanelReload(t *testing.T) {
	t.Parallel()
	now := time.Now()
	const host = "panel.example.org"
	bundle, roots := panelTestPair(t, []string{host}, now.Add(-time.Hour), now.Add(5*time.Hour))
	file := filepath.Join(t.TempDir(), "panel.pem")
	local := &tls.Certificate{}
	get := panelCertificateGetter(file, host, local, roots)
	remote := &tls.ClientHelloInfo{}
	if got, err := get(remote); err != nil || got != local {
		t.Fatal("first issuance must not block setup")
	}
	if err := publishPanelCertificate(file, host, bundle, roots); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("unprotected private key")
	}
	first, err := get(remote)
	if err != nil || first == local || first.Leaf.VerifyHostname(host) != nil {
		t.Fatal("missing default certificate for clients without SNI")
	}
	if got, err := get(&tls.ClientHelloInfo{ServerName: "localhost"}); err != nil || got != local {
		t.Fatal("local probes must still use the installer certificate")
	}
	wrong, otherRoots := panelTestPair(t, []string{"another.example.org"}, now, now.Add(time.Hour))
	if publishPanelCertificate(file, host, wrong, otherRoots) == nil || publishPanelCertificate(file, host, bundle, otherRoots) == nil {
		t.Fatal("accepted mismatched host or untrusted issuer")
	}
	if err := os.WriteFile(file, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, _ := get(remote); got != first {
		t.Fatal("invalid replacement displaced the last certificate")
	}
	newBundle, _ := panelTestPair(t, []string{host}, now, now.Add(12*time.Hour))
	roots.AppendCertsFromPEM(newBundle)
	if err := publishPanelCertificate(file, host, newBundle, roots); err != nil {
		t.Fatal(err)
	}
	if got, err := get(remote); err != nil || got == first || got == local {
		t.Fatal("renewed certificate was not activated")
	}
}

func TestPanelHTTPChallenge(t *testing.T) {
	t.Parallel()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	const host = "1.1.1.1"
	addr := ln.Addr().String()
	proof := webspec.HTTPProof{Host: host, Token: "abcdefghijklmnop", Value: "abcdefghijklmnop.abcdefghijklmnop"}
	sentinel := errors.New("order failure")
	issue := func(ctx context.Context, serve func([]webspec.HTTPProof) error) ([]byte, error) {
		if err := serve([]webspec.HTTPProof{proof}); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			host, path string
			status     int
		}{
			{host, "/.well-known/acme-challenge/" + proof.Token, 200},
			{"another.example.org", "/.well-known/acme-challenge/" + proof.Token, 404},
			{host, "/", 404},
		} {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Host = tc.host
			res, err := (&http.Client{Timeout: time.Second}).Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if res.StatusCode != tc.status {
				t.Errorf("unexpected response %d", res.StatusCode)
			}
		}
		return nil, sentinel
	}
	if _, err := withPanelChallenge(t.Context(), ln, host, issue); !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	reused, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", addr)
	if err != nil {
		t.Fatal("validation port still occupied")
	}
	_ = reused.Close()
}

func TestPanelRenewalAndAccount(t *testing.T) {
	t.Parallel()
	now := time.Now()
	leaf := &x509.Certificate{NotBefore: now, NotAfter: now.Add(160 * time.Hour)}
	due := now.Add(160*time.Hour - 160*time.Hour/3)
	if panelRenewalDue(leaf, due.Add(-time.Second)) || !panelRenewalDue(leaf, due) {
		t.Fatal("short-lived certificates must only renew in the final third")
	}
	file := filepath.Join(t.TempDir(), "account.der")
	first, err := panelAccount(file)
	if err != nil {
		t.Fatal(err)
	}
	again, err := panelAccount(file)
	if err != nil || !first.Equal(again) {
		t.Fatal("account was not reused")
	}
	if err := os.WriteFile(file, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := panelAccount(file); err == nil {
		t.Fatal("replaced unreadable account")
	}
}

func TestPanelCertificateConsent(t *testing.T) {
	t.Setenv("SOLOMAST_PANEL_TLS_HOST", "1.1.1.1")
	t.Setenv("SOLOMAST_PANEL_TLS_SOURCE", "auto")
	t.Setenv("SOLOMAST_PANEL_ACME_TERMS", "")
	if err := updatePanelCertificate(t.Context()); err == nil || err.Error() != "subscriber agreement not confirmed" {
		t.Fatal("missing consent did not stop the order")
	}
	for _, h := range []string{"127.0.0.1", "10.1.2.3", "panel.local", "dev.internal", "panel.test", "localhost", "example.invalid", "*.example.org", "../../invalid"} {
		if _, err := panelCertificatePath(h); err == nil {
			t.Errorf("offered public issuance for %q", h)
		}
	}
}
