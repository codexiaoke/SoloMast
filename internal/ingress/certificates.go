package ingress

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/pem"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"solomast/internal/appstore"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/webspec"
)

func aad(a appstore.Actor, key string) string { return a.Workspace.String() + ":hosting:" + key }

func (s *Service) protect(ctx context.Context, a appstore.Actor, r *Record, v *webspec.Spec, c Change, all []Record) error {
	secret := ""
	switch {
	case v.Kind == "acmeAccount":
		if r.Revision != 0 || c.PrivateKey != "" {
			return invalid()
		}
		key, err := signingKey(v.Algorithm)
		if err != nil {
			return err
		}
		secret, err = marshalKey(key)
		if err != nil {
			return err
		}
	case v.Kind == "authority" || v.Kind == "certificate":
		if r.Revision > 0 && (v.Kind == "authority" || r.Spec.Type == "acme" || v.Type == "acme") {
			return invalid()
		}
		if v.Type == "acme" && v.Kind == "certificate" {
			if r.Revision != 0 || c.PrivateKey != "" || v.Pem != "" {
				return invalid()
			}
			clearOrder(v)
			r.event("created")
			return nil
		}
		if v.Kind == "authority" || v.Type == "self" || v.Type == "ca" {
			var err error
			v.Pem, secret, err = s.localCertificate(ctx, a, *v, all)
			if err != nil {
				return err
			}
		} else {
			secret = c.PrivateKey
		}
		if err := readCertificate(v, secret); err != nil {
			return err
		}
		if v.Kind == "certificate" && v.Validate() != nil {
			return invalid()
		}
	case v.Kind == "site" && v.Username != "":
		if c.Password == "" && r.Spec.Username == v.Username && r.Secret != "" {
			return nil
		}
		if len(c.Password) < 10 || len(c.Password) > 72 {
			return invalid()
		}
		data, e := bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
		if e != nil {
			return e
		}
		secret = string(data)
	}
	r.Secret = ""
	if secret != "" {
		var err error
		r.Secret, err = s.Cipher.Encrypt(secret, aad(a, r.ID))
		return err
	}
	return nil
}
func certError() error {
	return apperr.InvalidArgument("HOSTING_CERT", "Verify the certificate, dates, names and private key.")
}

func readCertificate(v *webspec.Spec, secret string) error {
	if len(secret) > 32<<10 || len(v.Pem) > 64<<10 {
		return invalid()
	}
	pair, e := tls.X509KeyPair([]byte(v.Pem), []byte(secret))
	if e != nil || pair.Leaf == nil || time.Now().Before(pair.Leaf.NotBefore) || time.Now().After(pair.Leaf.NotAfter) || pair.Leaf.IsCA != (v.Kind == "authority") {
		return certError()
	}
	if v.Kind == "certificate" {
		if len(v.Hosts) == 0 {
			for _, name := range pair.Leaf.DNSNames {
				v.Hosts = append(v.Hosts, strings.ToLower(name))
			}
			for _, ip := range pair.Leaf.IPAddresses {
				v.Hosts = append(v.Hosts, ip.String())
			}
		}
		if len(v.Hosts) == 0 {
			return certError()
		}
		for _, h := range v.Hosts {
			if strings.HasPrefix(h, "*.") {
				ok := false
				for _, n := range pair.Leaf.DNSNames {
					if strings.EqualFold(n, h) {
						ok = true
						break
					}
				}
				if !ok {
					return certError()
				}
			} else if pair.Leaf.VerifyHostname(h) != nil {
				return certError()
			}
		}
	}
	// Retain only parsed public certificates, never comments or unrelated blocks.
	v.Pem = ""
	for _, der := range pair.Certificate {
		v.Pem += string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	}
	v.Expires = pair.Leaf.NotAfter.UTC().Format(time.DateOnly)
	v.Issuer = pair.Leaf.Issuer.CommonName
	sum := sha256.Sum256(pair.Leaf.Raw)
	v.Fingerprint = hex.EncodeToString(sum[:])
	return nil
}
