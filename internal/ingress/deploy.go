package ingress

import (
	"context"
	"time"

	"solomast/internal/appstore"
	"solomast/internal/platform/id"
	"solomast/internal/platform/webspec"
)

func (s *Service) deployBound(ctx context.Context, a appstore.Actor, cert Record) (Result, error) {
	result := Result{ID: cert.ID, State: "issued"}
	if err := s.hydrate(ctx, a, &cert); err != nil {
		return result, err
	}
	if cert.Spec.Pem == "" {
		return result, certError()
	}
	key, err := s.Cipher.Decrypt(cert.Secret, aad(a, cert.ID))
	if err != nil {
		return result, err
	}
	all, err := s.Store.List(ctx, a)
	if err != nil {
		return result, err
	}
	for _, row := range all {
		if row.Active.TLS != "certificate" || row.Active.CertificateID != cert.ID {
			continue
		}
		if result.State != "partial" {
			result.State = "deployed"
		}
		if row.Info.Installed != "" && row.Info.Installed == cert.Spec.Fingerprint {
			continue
		}
		if err = s.deployOne(ctx, a, cert, key, row.ID); err != nil {
			result.State = "partial"
		}
	}
	return result, nil
}

func (s *Service) deployOne(ctx context.Context, a appstore.Actor, cert Record, key, site string) error {
	// Each installation changes the workspace snapshot. Recheck the live binding before reserving each host.
	all, err := s.Store.List(ctx, a)
	if err != nil {
		return err
	}
	r := find(all, site)
	v := r.Active
	device := v.DeviceID
	g := gatewayFor(all, device)
	if find(all, cert.ID).Revision != cert.Revision || v.TLS != "certificate" || v.CertificateID != cert.ID || r.Operation != "" || r.Applied == 0 || busyDevice(all, device, "") {
		return Conflict()
	}
	r.Operation = id.NewOperation().String()
	if err = s.Store.Write(ctx, a, all, r, "deployCertificate"); err != nil {
		return err
	}
	p := webspec.Plan{ID: r.ID, Revision: r.Applied, Spec: v, Gateway: g.Active, Certificate: cert.Spec.Pem, Key: key}
	ok := false
	if g.Applied != 0 && g.State == "running" && p.CheckCertificate() == nil {
		op, cancel := context.WithTimeout(ctx, 35*time.Second)
		defer cancel()
		out, e := s.sendPlan(op, a, p, "renew")
		ok = e == nil && out.Content == "ready"
	}
	if ok {
		r.Info.Installed = cert.Spec.Fingerprint
		r.event("deployed")
	} else {
		r.event("deployFailed")
	}
	if err = s.finish(ctx, a, r); err != nil {
		return err
	}
	if !ok {
		return certError()
	}
	return nil
}
