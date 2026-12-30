package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"math/big"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"

	"solomast/internal/access"
	"solomast/internal/devices"
	"solomast/internal/platform/crypto"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
)

// DeviceGateway isolates the enrollment listener from browser and MCP credentials.
func DeviceGateway(ctx context.Context, svc *devices.Service, store access.Store, addr, certFile, keyFile, localFile string) (*http.Server, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	if cert.Leaf == nil || !cert.Leaf.IsCA {
		return nil, errors.New("invalid device issuer")
	}
	var local string
	if localFile != "" {
		raw, err := os.ReadFile(localFile) //nolint:gosec // Paths are supplied by the local service unit, never by a remote client.
		if err != nil {
			return nil, err
		}
		local = strings.TrimSpace(string(raw))
	}
	svc.Root = cert.Certificate[0]
	roots := x509.NewCertPool()
	roots.AddCert(cert.Leaf)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /pair", func(w http.ResponseWriter, r *http.Request) {
		var in proto.Enrollment
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil || len(in.Public) != ed25519.PublicKeySize || len(in.Token) < 32 {
			http.Error(w, "invalid enrollment", http.StatusBadRequest)
			return
		}
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		here := net.ParseIP(ip).IsLoopback() && local != "" && subtle.ConstantTimeCompare([]byte(in.Token), []byte(local)) == 1
		if here {
			cfg, err := store.GetSystemSettings(r.Context())
			if err != nil || cfg.DefaultWorkspaceID.IsZero() {
				http.Error(w, "waiting for setup", http.StatusServiceUnavailable)
				return
			}
			in.Workspace = cfg.DefaultWorkspaceID.String()
		}
		if _, err := id.ParseWorkspace(in.Workspace); err != nil {
			http.Error(w, "invalid invitation", http.StatusForbidden)
			return
		}
		k := devices.Key{Workspace: in.Workspace, ID: id.NewDevice().String()}
		serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
		if err != nil {
			http.Error(w, "issuer unavailable", http.StatusServiceUnavailable)
			return
		}
		leaf := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: k.ID, Organization: []string{k.Workspace}}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
		der, err := x509.CreateCertificate(rand.Reader, leaf, cert.Leaf, ed25519.PublicKey(in.Public), cert.PrivateKey)
		if err != nil || svc.Store.Pair(r.Context(), k, in.Public, crypto.HashToken(in.Token), here) != nil {
			http.Error(w, "invalid or consumed invitation", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/pkix-cert")
		_, _ = w.Write(der)
	})
	mux.HandleFunc("GET /connect", func(w http.ResponseWriter, r *http.Request) {
		if len(r.TLS.VerifiedChains) == 0 {
			http.Error(w, "certificate required", http.StatusForbidden)
			return
		}
		leaf := r.TLS.VerifiedChains[0][0]
		pub, ok := leaf.PublicKey.(ed25519.PublicKey)
		if !ok || leaf.IsCA || len(leaf.Subject.Organization) != 1 {
			http.Error(w, "identity rejected", http.StatusForbidden)
			return
		}
		k := devices.Key{Workspace: leaf.Subject.Organization[0], ID: leaf.Subject.CommonName}
		if !svc.Store.Bound(r.Context(), k, pub) {
			http.Error(w, "device revoked", http.StatusForbidden)
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		session, cancel := context.WithDeadline(r.Context(), leaf.NotAfter)
		defer cancel()
		svc.Serve(session, k, pub, c)
	})
	return &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx },
		TLSConfig:   &tls.Config{Certificates: []tls.Certificate{cert}, ClientCAs: roots, ClientAuth: tls.VerifyClientCertIfGiven, MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"}}}, nil
}
