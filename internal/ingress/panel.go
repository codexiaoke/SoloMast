package ingress

import (
	"context"
	"crypto/ecdsa"

	"solomast/internal/appstore"
	"solomast/internal/platform/id"
	"solomast/internal/platform/webspec"
)

// IssuePanelCertificate uses the installation account before a workspace exists.
func IssuePanelCertificate(ctx context.Context, account *ecdsa.PrivateKey, host string, terms bool, serve func([]webspec.HTTPProof) error) ([]byte, error) {
	if !terms || !webspec.PublicHTTPHost(host) {
		return nil, errIssue
	}
	v := webspec.Spec{Hosts: []string{host}, ACMETerms: terms, Validation: "http"}
	cert, key, err := orderCertificate(ctx, account, v, serve)
	if err != nil {
		return nil, err
	}
	return []byte(cert + key), nil
}

// PanelCertificate is restricted to an operator-selected, renewable workspace certificate.
func (s *Service) PanelCertificate(ctx context.Context, ws id.WorkspaceID, key string) ([]byte, error) {
	a := appstore.Actor{Workspace: ws}
	all, err := s.Store.List(ctx, a)
	if err != nil {
		return nil, err
	}
	cert := find(all, key)
	if cert.State != "saved" || cert.Operation != "" || cert.Spec.Kind != "certificate" || cert.Spec.Type != "acme" || !cert.Spec.AutoRenew {
		return nil, linked()
	}
	if err := s.hydrate(ctx, a, &cert); err != nil {
		return nil, err
	}
	raw, err := s.Cipher.Decrypt(cert.Secret, aad(a, cert.ID))
	if err != nil {
		return nil, err
	}
	return []byte(cert.Spec.Pem + raw), nil
}
