package ingress

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"strings"
	"time"

	"solomast/internal/appstore"
	"solomast/internal/platform/webspec"
)

// CertificateInfo tracks a live installation or an order outside immutable configuration history.
type CertificateInfo struct {
	Order      string
	Challenges []string
	Installed  string
	Events     []string
}

func (r *Record) event(code string) {
	r.Info.Events = append([]string{time.Now().UTC().Format(time.RFC3339) + " " + code}, r.Info.Events...)
	if len(r.Info.Events) > 50 {
		r.Info.Events = r.Info.Events[:50]
	}
}

func signingKey(algorithm string) (*ecdsa.PrivateKey, error) {
	curve := elliptic.P256()
	if algorithm == "ec384" {
		curve = elliptic.P384()
	}
	return ecdsa.GenerateKey(curve, rand.Reader)
}

func (s *Service) signer(ctx context.Context, a appstore.Actor, r Record) (*ecdsa.PrivateKey, string, error) {
	if err := s.hydrate(ctx, a, &r); err != nil {
		return nil, "", err
	}
	raw, err := s.Cipher.Decrypt(r.Secret, aad(a, r.ID))
	if err != nil {
		return nil, "", err
	}
	b, _ := pem.Decode([]byte(raw))
	if b == nil {
		return nil, "", certError()
	}
	key, err := x509.ParseECPrivateKey(b.Bytes)
	return key, r.Spec.Pem, err
}

func (s *Service) localCertificate(ctx context.Context, a appstore.Actor, v webspec.Spec, all []Record) (string, string, error) {
	key, err := signingKey(v.Algorithm)
	if err != nil {
		return "", "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if err != nil {
		return "", "", err
	}
	now := time.Now().UTC()
	leaf := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: v.Name}, NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature}
	if v.Kind == "authority" {
		leaf.IsCA = true
		leaf.BasicConstraintsValid = true
		leaf.MaxPathLenZero = true
		leaf.KeyUsage |= x509.KeyUsageCertSign | x509.KeyUsageCRLSign
		leaf.NotAfter = now.AddDate(10, 0, 0)
	} else {
		leaf.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		leaf.Subject.CommonName = v.Hosts[0]
		for _, h := range v.Hosts {
			if ip := net.ParseIP(h); ip != nil {
				leaf.IPAddresses = append(leaf.IPAddresses, ip)
			} else {
				leaf.DNSNames = append(leaf.DNSNames, h)
			}
		}
	}
	parent, signer, chain := leaf, key, ""
	if v.Type == "ca" && v.Kind == "certificate" {
		ca := find(all, v.AuthorityID)
		if ca.Spec.Kind != "authority" {
			return "", "", linked()
		}
		signer, chain, err = s.signer(ctx, a, ca)
		if err != nil {
			return "", "", err
		}
		block, _ := pem.Decode([]byte(chain))
		if block == nil {
			return "", "", certError()
		}
		parent, err = x509.ParseCertificate(block.Bytes)
		if err != nil || !parent.IsCA || !parent.NotAfter.After(now) {
			return "", "", certError()
		}
		if leaf.NotAfter.After(parent.NotAfter) {
			leaf.NotAfter = parent.NotAfter
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, leaf, parent, &key.PublicKey, signer)
	if err != nil {
		return "", "", err
	}
	raw, err := marshalKey(key)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})) + chain, raw, err
}

func clearOrder(v *webspec.Spec) {
	v.Pem, v.Issuer, v.Fingerprint, v.Expires = "", "", "", ""
	v.ACMEEmail = ""
	if v.AccountID != "" {
		v.ACMETerms = false
	}
	v.DNSZone = strings.ToLower(strings.TrimSpace(v.DNSZone))
}
