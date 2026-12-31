package ingress

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"solomast/internal/appstore"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/webspec"
)

func issue(hosts []string) (string, string, error) {
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return "", "", e
	}
	n, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if e != nil {
		return "", "", e
	}
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: n, Subject: pkix.Name{CommonName: hosts[0]}, NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	for _, host := range hosts {
		if ip := net.ParseIP(host); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, host)
		}
	}
	cert, e := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if e != nil {
		return "", "", e
	}
	der, e := x509.MarshalPKCS8PrivateKey(key)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert})), string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), e
}

func aad(a appstore.Actor, key string) string { return a.Workspace.String() + ":hosting:" + key }

func (s *Service) protect(a appstore.Actor, r *Record, v *webspec.Spec, c Change) error {
	secret := ""
	switch {
	case v.Kind == "certificate":
		var e error
		secret = c.PrivateKey
		if v.Type == "self" {
			v.Pem, secret, e = issue(v.Hosts)
		}
		if e != nil {
			return e
		}
		if len(secret) > 32<<10 {
			return invalid()
		}
		pair, e := tls.X509KeyPair([]byte(v.Pem), []byte(secret))
		if e != nil || pair.Leaf == nil || time.Now().Before(pair.Leaf.NotBefore) || time.Now().After(pair.Leaf.NotAfter) {
			return certError()
		}
		for _, h := range v.Hosts {
			if pair.Leaf.VerifyHostname(strings.Replace(h, "*.", "check.", 1)) != nil {
				return certError()
			}
		}
		// Strip PEM comments and non-certificate blocks before returning public material.
		v.Pem = ""
		for _, der := range pair.Certificate {
			v.Pem += string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
		}
		v.Expires = pair.Leaf.NotAfter.UTC().Format(time.DateOnly)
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
