package ingress

import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"errors"
	"slices"
	"strconv"
	"time"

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

// WithPanelGateway reserves the paired local gateway for an installation account order.
// No workspace account or site key is shared with the panel certificate task.
func (s *Service) WithPanelGateway(ctx context.Context, a appstore.Actor, host string, issue func(context.Context, func([]webspec.HTTPProof) error) ([]byte, error)) (bundle []byte, err error) {
	if !webspec.PublicHTTPHost(host) || a.Workspace.IsZero() || a.User.IsZero() {
		return nil, invalid()
	}
	hosts, err := s.Apps.Fleet.List(ctx, a.Workspace.String())
	if err != nil {
		return nil, err
	}
	var device string
	for _, h := range hosts {
		if h.Local && h.Online && h.Snapshot.RootAccess && h.Snapshot.Apps && !h.Snapshot.Paused {
			if device != "" {
				return nil, Conflict()
			}
			device = h.ID
		}
	}
	if device == "" {
		return nil, linked()
	}
	all, err := s.Store.List(ctx, a)
	if err != nil {
		return nil, err
	}
	g := gatewayFor(all, device)
	if !g.httpChallengeGateway() || g.Active.DeviceID != device {
		return nil, linked()
	}
	if busyDevice(all, device, "") {
		return nil, Conflict()
	}
	// Write rechecks current owner privileges and the workspace snapshot before dispatch.
	g.Operation = id.NewOperation().String()
	if err = s.Store.Write(ctx, a, all, g, "panelProof"); err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, s.finish(ctx, a, g)) }()
	// An external server may have replaced a gateway since the last observation.
	plan := webspec.Plan{ID: g.ID, Revision: g.Applied, Spec: webspec.Spec{Kind: "gateway", DeviceID: device}}
	out, err := s.sendPlan(ctx, a, plan, "inspect")
	if err != nil || out.Content != "running" || out.Revision != strconv.Itoa(g.Applied) {
		return nil, linked()
	}
	// The gateway ID is stable across retries and has no site file of its own.
	proof := Record{ID: g.ID, Revision: g.Applied, Spec: webspec.Spec{ValidationDeviceID: device}}
	var cleanup func() error
	bundle, err = issue(ctx, func(rows []webspec.HTTPProof) error {
		if cleanup != nil || len(rows) != 1 || rows[0].Host != host {
			return errIssue
		}
		var e error
		cleanup, e = s.presentHTTP(ctx, a, proof, all, rows)
		return e
	})
	if cleanup != nil {
		err = errors.Join(err, cleanup())
	}
	return bundle, err
}

func (r Record) renewablePanelSource() bool {
	return r.State == "saved" && r.Operation == "" && r.Spec.Kind == "certificate" && r.Spec.Type == "acme" && r.Spec.AutoRenew
}

// SuggestPanelCertificate consults only the public index. Binding still requires
// the operator's selection and verification of the actual published key pair.
func (s *Service) SuggestPanelCertificate(ctx context.Context, ws id.WorkspaceID, host string) (string, error) {
	if ws.IsZero() || !webspec.PublicHTTPHost(host) {
		return "", invalid()
	}
	all, err := s.Store.List(ctx, appstore.Actor{Workspace: ws})
	if err != nil {
		return "", err
	}
	var candidate string
	until := time.Now()
	for _, r := range all {
		if !r.renewablePanelSource() || r.TLSExpires == nil || !r.TLSExpires.After(until) {
			continue
		}
		// IPs need an exact match. DNS wildcards follow the same rules as the final TLS check.
		names := x509.Certificate{DNSNames: r.Spec.Hosts}
		if slices.Contains(r.Spec.Hosts, host) || names.VerifyHostname(host) == nil {
			candidate, until = r.ID, *r.TLSExpires
		}
	}
	return candidate, nil
}

// PanelCertificate is restricted to an operator-selected, renewable workspace certificate.
func (s *Service) PanelCertificate(ctx context.Context, ws id.WorkspaceID, key string) ([]byte, error) {
	a := appstore.Actor{Workspace: ws}
	all, err := s.Store.List(ctx, a)
	if err != nil {
		return nil, err
	}
	cert := find(all, key)
	if !cert.renewablePanelSource() {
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
