package ingress

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"golang.org/x/crypto/acme"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"solomast/internal/platform/webspec"
	"strings"
	"testing"
	"time"
)

func TestACMEOrder(t *testing.T) {
	account, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	v := webspec.Spec{Hosts: []string{"demo.test", "www.demo.test"}, ACMEEmail: "owner@demo.test", ACMETerms: true}
	var chain []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "http://" + r.Host
		w.Header().Set("Replay-Nonce", "nonce")
		w.Header().Set("Content-Type", "application/json")
		send := func(status int, s string) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(strings.ReplaceAll(s, "$url", base)))
		}
		switch r.URL.Path {
		case "/directory":
			send(200, `{"newNonce":"$url/nonce","newAccount":"$url/account","newOrder":"$url/orders"}`)
		case "/nonce":
			w.WriteHeader(http.StatusOK)
		case "/account":
			w.Header().Set("Location", base+"/accounts/1")
			send(201, `{"status":"valid"}`)
		case "/orders":
			w.Header().Set("Location", base+"/orders/1")
			send(201, `{"status":"pending","authorizations":["$url/auth/a","$url/auth/b"],"finalize":"$url/finalize"}`)
		case "/auth/a", "/auth/b":
			host, token := v.Hosts[0], "challengeTokenDemo"
			if r.URL.Path == "/auth/b" {
				host, token = v.Hosts[1], "challengeTokenDemoTwo"
			}
			send(200, fmt.Sprintf(`{"identifier":{"type":"dns","value":"%s"},"status":"pending","challenges":[{"type":"http-01","url":"$url/accept","token":"%s"}]}`, host, token))
		case "/accept":
			send(200, `{"type":"http-01","status":"valid"}`)
		case "/orders/1":
			send(200, `{"status":"ready","finalize":"$url/finalize"}`)
		case "/finalize":
			var signed struct{ Payload string }
			var finalize struct{ CSR string }
			_ = json.NewDecoder(r.Body).Decode(&signed)
			data, _ := base64.RawURLEncoding.DecodeString(signed.Payload)
			_ = json.Unmarshal(data, &finalize)
			der, _ := base64.RawURLEncoding.DecodeString(finalize.CSR)
			req, e := x509.ParseCertificateRequest(der)
			if e != nil || req.CheckSignature() != nil || !slices.Equal(req.DNSNames, v.Hosts) {
				t.Error("missing host in CSR")
				w.WriteHeader(400)
				return
			}
			cert := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: req.DNSNames, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(60 * 24 * time.Hour)}
			chain, e = x509.CreateCertificate(rand.Reader, cert, cert, req.PublicKey, account)
			if e != nil {
				t.Error(e)
			}
			send(200, `{"status":"valid","certificate":"$url/chain"}`)
		case "/chain":
			w.Header().Set("Content-Type", "application/pem-certificate-chain")
			_ = pem.Encode(w, &pem.Block{Type: "CERTIFICATE", Bytes: chain})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	var staged int
	cert, key, err := issueOrder(ctx, &acme.Client{DirectoryURL: srv.URL + "/directory", Key: account, HTTPClient: srv.Client()}, v, func(rows []webspec.HTTPProof) error {
		staged = len(rows)
		for i, p := range rows {
			if !strings.HasPrefix(p.Value, p.Token+".") || p.Host != v.Hosts[i] {
				t.Fatal("wrong challenge")
			}
		}
		return nil
	})
	if err != nil || staged != 2 || (webspec.Plan{Spec: v, Certificate: cert, Key: key}).CheckCertificate() != nil {
		t.Fatalf("issuance: %v (%d proofs)", err, staged)
	}
}
