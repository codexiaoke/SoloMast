package ingress

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/acme"

	"solomast/internal/appstore"
	"solomast/internal/platform/webspec"
)

// Certificate contains the public chain and the sealed certificate key.
type Certificate struct {
	Chain, EncryptedKey string
	RenewAfter          time.Time
}

// IssueCertificate permits an offline issuer in integration tests.
type IssueCertificate func(context.Context, *ecdsa.PrivateKey, webspec.Spec, func([]webspec.HTTPProof) error) (string, string, error)

var errIssue = errors.New("certificate order failed")

type acmeTransport struct{}

func (acmeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != "acme-v02.api.letsencrypt.org" || req.URL.User != nil {
		return nil, errIssue
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		return nil, errIssue
	}
	resp.Body = io.NopCloser(bytes.NewReader(data))
	return resp, nil
}

func orderCertificate(ctx context.Context, key *ecdsa.PrivateKey, v webspec.Spec, serve func([]webspec.HTTPProof) error) (string, string, error) {
	return issueOrder(ctx, acmeClient(key), v, serve)
}

func acmeClient(key *ecdsa.PrivateKey) *acme.Client {
	return &acme.Client{Key: key, DirectoryURL: acme.LetsEncryptURL, HTTPClient: &http.Client{Timeout: 15 * time.Second, Transport: acmeTransport{}, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}
}

func issueOrder(ctx context.Context, client *acme.Client, v webspec.Spec, serve func([]webspec.HTTPProof) error) (string, string, error) {
	return requestOrder(ctx, client, v, serve, &CertificateInfo{})
}

var errAwaitTXT = errors.New("waiting for manual DNS")

func requestOrder(ctx context.Context, client *acme.Client, v webspec.Spec, serve func([]webspec.HTTPProof) error, info *CertificateInfo) (string, string, error) {
	if !v.ACMETerms || len(v.Hosts) == 0 {
		return "", "", errIssue
	}
	identifiers := acme.DomainIDs(v.Hosts...)
	template := &x509.CertificateRequest{}
	for i, h := range v.Hosts {
		if ip := net.ParseIP(h); ip != nil {
			if v.Validation != "" && v.Validation != "http" {
				return "", "", errIssue
			}
			identifiers[i].Type = "ip"
			template.IPAddresses = append(template.IPAddresses, ip)
		} else {
			template.DNSNames = append(template.DNSNames, h)
		}
	}
	registration := &acme.Account{}
	if v.ACMEEmail != "" {
		registration.Contact = []string{"mailto:" + v.ACMEEmail}
	}
	_, err := client.Register(ctx, registration, acme.AcceptTOS)
	if err != nil && !errors.Is(err, acme.ErrAccountAlreadyExists) {
		return "", "", errIssue
	}
	var order *acme.Order
	resuming := info.Order != ""
	if resuming {
		order, err = client.GetOrder(ctx, info.Order)
	} else {
		var options []acme.OrderOption
		// Let's Encrypt requires the short-lived profile for any order containing an IP.
		if len(template.IPAddresses) > 0 {
			options = append(options, acme.WithOrderIssuanceProfile("shortlived"))
		}
		order, err = client.AuthorizeOrder(ctx, identifiers, options...)
	}
	dns := v.Validation == "manual" || v.Validation == "dns"
	method := "http-01"
	if dns {
		method = "dns-01"
	}
	if err != nil || len(order.AuthzURLs) > len(v.Hosts) {
		return "", "", errIssue
	}
	if resuming {
		order.URI = info.Order
	}
	var pending []*acme.Challenge
	var proofs []webspec.HTTPProof
	for _, u := range order.AuthzURLs {
		auth, e := client.GetAuthorization(ctx, u)
		if e != nil {
			return "", "", errIssue
		}
		name := auth.Identifier.Value
		if auth.Wildcard {
			name = "*." + name
		}
		if !slices.Contains(identifiers, acme.AuthzID{Type: auth.Identifier.Type, Value: name}) {
			return "", "", errIssue
		}
		if auth.Status == acme.StatusValid {
			continue
		}
		var selected *acme.Challenge
		for _, c := range auth.Challenges {
			if c.Type == method {
				selected = c
				break
			}
		}
		if selected == nil {
			return "", "", errIssue
		}
		var value string
		if dns {
			value, e = client.DNS01ChallengeRecord(selected.Token)
		} else {
			value, e = client.HTTP01ChallengeResponse(selected.Token)
		}
		if e != nil {
			return "", "", errIssue
		}
		pending = append(pending, selected)
		proofs = append(proofs, webspec.HTTPProof{Host: auth.Identifier.Value, Token: selected.Token, Value: value})
	}
	// Every hostname must be reachable before the CA is allowed to start probing.
	if len(proofs) != 0 {
		if v.Validation == "manual" {
			if !resuming {
				info.Order = order.URI
				for _, row := range proofs {
					info.Challenges = append(info.Challenges, "_acme-challenge."+row.Host+" "+row.Value)
				}
				return "", "", errAwaitTXT
			}
		} else if err = serve(proofs); err != nil {
			return "", "", err
		}
	}
	for _, ch := range pending {
		if _, err = client.Accept(ctx, ch); err != nil {
			return "", "", errIssue
		}
	}
	ready, err := client.WaitOrder(ctx, order.URI)
	if err != nil || ready.Status != acme.StatusReady {
		return "", "", errIssue
	}
	leaf, err := signingKey(v.Algorithm)
	if err != nil {
		return "", "", errIssue
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, template, leaf)
	if err != nil {
		return "", "", errIssue
	}
	certs, _, err := client.CreateCertFromOrder(ctx, ready, csr, true)
	if err != nil || len(certs) == 0 {
		return "", "", errIssue
	}
	var bundle strings.Builder
	for _, der := range certs {
		if err = pem.Encode(&bundle, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
			return "", "", errIssue
		}
	}
	secret, err := marshalKey(leaf)
	return bundle.String(), secret, err
}

func marshalKey(key *ecdsa.PrivateKey) (string, error) {
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})), nil
}

func (s *Service) orderAccount(ctx context.Context, a appstore.Actor, account Record, v *webspec.Spec) (*ecdsa.PrivateKey, error) {
	if v.AccountID == "" {
		// Legacy site accounts require a valid email, so the empty slot is reserved per workspace.
		return s.acmeKey(ctx, a, "")
	}
	v.ACMEEmail, v.ACMETerms = account.Spec.ACMEEmail, account.Spec.ACMETerms
	key, _, err := s.signer(ctx, a, account)
	return key, err
}

func (s *Service) acmeKey(ctx context.Context, a appstore.Actor, email string) (*ecdsa.PrivateKey, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	raw, err := marshalKey(key)
	if err != nil {
		return nil, err
	}
	scope := aad(a, "acme-account:"+email)
	wrapped, err := s.Cipher.Encrypt(raw, scope)
	if err != nil {
		return nil, err
	}
	wrapped, err = s.Store.Account(ctx, a, email, wrapped)
	if err != nil {
		return nil, err
	}
	raw, err = s.Cipher.Decrypt(wrapped, scope)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode([]byte(raw))
	if block == nil {
		return nil, errIssue
	}
	return x509.ParseECPrivateKey(block.Bytes)
}

func (s *Service) prepareCertificate(ctx context.Context, a appstore.Actor, p *webspec.Plan, renewing *time.Time, serve func([]webspec.HTTPProof) error) (time.Time, time.Time, error) {
	var zero time.Time
	saved, err := s.Store.Certificate(ctx, a, p.ID)
	if err != nil {
		return zero, zero, err
	}
	scope := aad(a, "acme-leaf:"+p.ID)
	if saved.Chain != "" && time.Now().Before(saved.RenewAfter) {
		p.Certificate = saved.Chain
		p.Key, err = s.Cipher.Decrypt(saved.EncryptedKey, scope)
		if err != nil {
			return zero, zero, err
		}
		if p.CheckCertificate() == nil {
			pair, _ := tls.X509KeyPair([]byte(p.Certificate), []byte(p.Key))
			// A retry may install a newer order after a failed reload, but the
			// certificate already in service cannot satisfy an explicit renewal.
			if len(pair.Leaf.DNSNames)+len(pair.Leaf.IPAddresses) == len(p.Spec.Hosts) && (renewing == nil || pair.Leaf.NotAfter.After(*renewing)) {
				return pair.Leaf.NotAfter, saved.RenewAfter, nil
			}
		}
		p.Key, p.Certificate = "", ""
	}
	account, err := s.acmeKey(ctx, a, p.Spec.ACMEEmail)
	if err != nil {
		return zero, zero, err
	}
	issuer := s.Issue
	if issuer == nil {
		issuer = orderCertificate
	}
	p.Certificate, p.Key, err = issuer(ctx, account, p.Spec, serve)
	if err != nil || p.CheckCertificate() != nil {
		return zero, zero, errIssue
	}
	pair, err := tls.X509KeyPair([]byte(p.Certificate), []byte(p.Key))
	if err != nil || pair.Leaf == nil {
		return zero, zero, errIssue
	}
	end := pair.Leaf.NotAfter
	due := end.Add(-end.Sub(pair.Leaf.NotBefore) / 3)
	wrapped, err := s.Cipher.Encrypt(p.Key, scope)
	if err != nil {
		return zero, zero, err
	}
	// Retain successful orders across failed reloads to avoid duplicate issuance on retry.
	err = s.Store.SaveCertificate(ctx, a, p.ID, Certificate{Chain: p.Certificate, EncryptedKey: wrapped, RenewAfter: due})
	return end, due, err
}
