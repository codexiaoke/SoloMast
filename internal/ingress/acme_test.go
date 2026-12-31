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
	"errors"
	"fmt"
	"golang.org/x/crypto/acme"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"solomast/internal/platform/webspec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestACMEOrder(t *testing.T) {
	t.Run("domains", func(t *testing.T) { checkACMEOrder(t, false) })
	t.Run("domain and public IP", func(t *testing.T) { checkACMEOrder(t, true) })
}

func checkACMEOrder(t *testing.T, withIP bool) {
	account, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	v := webspec.Spec{Hosts: []string{"demo.test", "www.demo.test"}, ACMEEmail: "owner@demo.test", ACMETerms: true}
	if withIP {
		v.Hosts[1] = "1.1.1.1"
	}
	var chain []byte
	var dns atomic.Bool
	var orders, accepted atomic.Int32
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
			send(200, `{"newNonce":"$url/nonce","newAccount":"$url/account","newOrder":"$url/orders","meta":{"profiles":{"shortlived":"short"}}}`)
		case "/nonce":
			w.WriteHeader(http.StatusOK)
		case "/account":
			var signed struct{ Payload string }
			var body struct{ Contact []string }
			if json.NewDecoder(r.Body).Decode(&signed) != nil {
				t.Error("missing account request")
			}
			raw, e := base64.RawURLEncoding.DecodeString(signed.Payload)
			if e != nil || json.Unmarshal(raw, &body) != nil {
				t.Error("invalid account request")
			}
			if dns.Load() && len(body.Contact) > 0 || !dns.Load() && !slices.Equal(body.Contact, []string{"mailto:owner@demo.test"}) {
				t.Error("incorrect contact for account mode")
			}
			w.Header().Set("Location", base+"/accounts/1")
			send(201, `{"status":"valid"}`)
		case "/orders":
			var signed struct{ Payload string }
			var body struct {
				Profile     string
				Identifiers []acme.AuthzID
			}
			_ = json.NewDecoder(r.Body).Decode(&signed)
			data, _ := base64.RawURLEncoding.DecodeString(signed.Payload)
			want, profile := acme.DomainIDs(v.Hosts...), ""
			if withIP {
				want[1].Type, profile = "ip", "shortlived"
			}
			if json.Unmarshal(data, &body) != nil || !slices.Equal(body.Identifiers, want) || body.Profile != profile {
				t.Errorf("incorrect order identifiers or profile: %+v", body)
			}
			orders.Add(1)
			w.Header().Set("Location", base+"/orders/1")
			send(201, `{"status":"pending","authorizations":["$url/auth/a","$url/auth/b"],"finalize":"$url/finalize"}`)
		case "/auth/a", "/auth/b":
			host, token := v.Hosts[0], "challengeTokenDemo"
			if r.URL.Path == "/auth/b" {
				host, token = v.Hosts[1], "challengeTokenDemoTwo"
			}
			if dns.Load() {
				send(200, fmt.Sprintf(`{"wildcard":%t,"identifier":{"type":"dns","value":"demo.test"},"status":"pending","challenges":[{"type":"dns-01","url":"$url/accept","token":"%s"}]}`, r.URL.Path == "/auth/b", token))
				return
			}
			kind := "dns"
			if withIP && r.URL.Path == "/auth/b" {
				kind = "ip"
			}
			send(200, fmt.Sprintf(`{"identifier":{"type":"%s","value":"%s"},"status":"pending","challenges":[{"type":"http-01","url":"$url/accept","token":"%s"}]}`, kind, host, token))
		case "/accept":
			accepted.Add(1)
			send(200, `{"type":"http-01","status":"valid"}`)
		case "/orders/1":
			if dns.Load() && accepted.Load() == 2 {
				send(200, `{"status":"pending","authorizations":["$url/auth/a","$url/auth/b"],"finalize":"$url/finalize"}`)
				return
			}
			send(200, `{"status":"ready","finalize":"$url/finalize"}`)
		case "/finalize":
			var signed struct{ Payload string }
			var finalize struct{ CSR string }
			_ = json.NewDecoder(r.Body).Decode(&signed)
			data, _ := base64.RawURLEncoding.DecodeString(signed.Payload)
			_ = json.Unmarshal(data, &finalize)
			der, _ := base64.RawURLEncoding.DecodeString(finalize.CSR)
			req, e := x509.ParseCertificateRequest(der)
			names := v.Hosts
			if withIP {
				names = names[:1]
			}
			if e != nil || req.CheckSignature() != nil || !slices.Equal(req.DNSNames, names) ||
				withIP && (len(req.IPAddresses) != 1 || !req.IPAddresses[0].Equal(net.ParseIP(v.Hosts[1]))) {
				t.Error("missing host in CSR")
				w.WriteHeader(400)
				return
			}
			cert := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: req.DNSNames, IPAddresses: req.IPAddresses, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(60 * 24 * time.Hour)}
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
	if withIP {
		return
	}
	dns.Store(true)
	v.ACMEEmail = ""
	v.Hosts = []string{"demo.test", "*.demo.test"}
	v.Validation = "manual"
	info := CertificateInfo{}
	manual := func() error {
		_, _, e := requestOrder(ctx, &acme.Client{DirectoryURL: srv.URL + "/directory", Key: account, HTTPClient: srv.Client()}, v, nil, &info)
		return e
	}
	if e := manual(); !errors.Is(e, errAwaitTXT) || len(info.Challenges) != 2 || info.Challenges[0] == info.Challenges[1] || !strings.HasPrefix(info.Challenges[0], "_acme-challenge.demo.test ") || accepted.Load() != 2 {
		t.Fatalf("unexpected manual challenge %v", e)
	}
	if e := manual(); e != nil || orders.Load() != 2 || accepted.Load() != 4 {
		t.Fatalf("manual resume %v", e)
	}
}
