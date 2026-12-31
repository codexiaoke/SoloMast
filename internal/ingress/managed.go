package ingress

import (
	"context"
	"crypto/tls"
	"errors"
	"slices"
	"strings"
	"time"

	"solomast/internal/appstore"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/platform/webspec"
)

func (s *Service) manage(ctx context.Context, a appstore.Actor, c Change, r Record, all []Record) (Result, error) {
	result := Result{ID: r.ID}
	if c.Action == "deployCertificate" {
		return s.deployBound(ctx, a, r)
	}
	if c.Action == "editCertificate" {
		if err := s.hydrate(ctx, a, &r); err != nil {
			return result, err
		}
		r.Spec.Name = strings.TrimSpace(c.Spec.Name)
		r.Spec.Note = c.Spec.Note
		if r.Spec.Type == "acme" {
			if r.Spec.Validation == "dns" && c.Spec.ConnectionID != "" {
				r.Spec.ConnectionID = c.Spec.ConnectionID
				r.Spec.ConnectionRevision = c.Spec.ConnectionRevision
			}
			if r.Spec.Validation == "http" && c.Spec.ValidationDeviceID != "" {
				r.Spec.ValidationDeviceID = c.Spec.ValidationDeviceID
			}
			r.Spec.AutoRenew = c.Spec.AutoRenew
			if !r.Spec.AutoRenew {
				r.TLSRetry = nil
			} else if r.TLSExpires != nil && r.TLSRetry == nil {
				raw, err := s.Cipher.Decrypt(r.Secret, aad(a, r.ID))
				if err != nil {
					return result, err
				}
				if err = activateCertificate(&r, a, raw); err != nil {
					return result, err
				}
			}
		}
		if r.Spec.Validate() != nil {
			return result, invalid()
		}
		r.Revision++
		r.event("edited")
		result.State = r.State
		return result, s.Store.Write(ctx, a, all, r, c.Action)
	}
	v := r.Spec
	account := find(all, v.AccountID)
	if v.Type != "acme" || v.AccountID != "" && account.Spec.Kind != "acmeAccount" || v.Validate() != nil || c.Action == "verify" && (v.Validation != "manual" || r.Info.Order == "") {
		return result, invalid()
	}
	if c.Action != "verify" {
		r.Info.Order = ""
		r.Info.Challenges = nil
	}
	if v.Validation == "http" {
		g := gatewayFor(all, v.ValidationDeviceID)
		if !g.httpChallengeGateway() {
			return result, linked()
		}
		if busyDevice(all, v.ValidationDeviceID, r.ID) {
			return result, Conflict()
		}
	}
	r.Operation = id.NewOperation().String()
	r.event(c.Action)
	if err := s.Store.Write(ctx, a, all, r, c.Action); err != nil {
		return result, err
	}
	op, cancel := context.WithTimeout(context.WithoutCancel(ctx), 240*time.Second)
	defer cancel()
	// Keep the previous valid revision and timer until both chain and private key pass verification.
	updated := r
	err := s.orderManaged(op, a, &updated, account, all)
	if errors.Is(err, errAwaitTXT) {
		r.Info = updated.Info
		r.TLSState = "pendingDNS"
		r.event("pendingDNS")
		result.State = "pendingDNS"
		return result, s.finish(op, a, r)
	}
	if err != nil {
		r.TLSState = "failed"
		r.event("failed")
		r.Info.Order = ""
		r.Info.Challenges = nil
		if r.Spec.AutoRenew && r.TLSExpires != nil {
			due := time.Now().UTC().Add(6 * time.Hour)
			r.TLSRetry = &due
			r.Schedule = true
		}
		if e := s.finish(op, a, r); e != nil {
			return result, e
		}
		return result, apperr.Conflict("HOSTING_ACME", "Certificate issuance failed. Check the selected challenge and retry.")
	}
	updated.Revision++
	updated.Info.Order = ""
	updated.Info.Challenges = nil
	updated.State = "saved"
	updated.event("issued")
	if err = s.Store.Write(op, a, nil, updated, "issued"); err != nil {
		return result, err
	}
	return s.deployBound(op, a, updated)
}

func activateCertificate(r *Record, a appstore.Actor, raw string) error {
	pair, err := tls.X509KeyPair([]byte(r.Spec.Pem), []byte(raw))
	if err != nil || pair.Leaf == nil {
		return certError()
	}
	end := pair.Leaf.NotAfter
	due := end.Add(-end.Sub(pair.Leaf.NotBefore) / 3)
	r.activatedTLS(a, r.Spec, end, due)
	return nil
}

func (s *Service) orderManaged(ctx context.Context, a appstore.Actor, r *Record, account Record, all []Record) error {
	v := r.Spec
	key, err := s.orderAccount(ctx, a, account, &v)
	if err != nil {
		return err
	}
	order, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	var cleanup func() error
	serve := func(rows []webspec.HTTPProof) error {
		var e error
		if v.Validation == "http" {
			cleanup, e = s.presentHTTP(order, a, *r, all, rows)
		} else if v.Validation == "dns" && s.PresentDNS != nil {
			cleanup, e = s.PresentDNS(order, a, v, rows)
		} else {
			return errIssue
		}
		return e
	}
	var raw string
	if s.Issue != nil && v.Validation != "manual" {
		r.Spec.Pem, raw, err = s.Issue(order, key, v, serve)
	} else {
		r.Spec.Pem, raw, err = requestOrder(order, acmeClient(key), v, serve, &r.Info)
	}
	if cleanup != nil && cleanup() != nil {
		r.event("cleanupFailed")
	}
	if err != nil {
		return err
	}
	if err = readCertificate(&r.Spec, raw); err != nil {
		return err
	}
	r.Secret, err = s.Cipher.Encrypt(raw, aad(a, r.ID))
	if err != nil {
		return err
	}
	return activateCertificate(r, a, raw)
}

func (r Record) httpChallengeGateway() bool {
	return r.Applied > 0 && r.State == "running" && r.Active.Port == 80 &&
		(r.Active.Engine == "openresty" || r.Active.Engine == "nginx")
}

func busyDevice(all []Record, device, skip string) bool {
	for _, r := range all {
		if r.ID != skip && r.Operation != "" && time.Since(r.Updated) < 5*time.Minute && (r.Spec.DeviceID == device || r.Spec.ValidationDeviceID == device) {
			return true
		}
	}
	return false
}

func (s *Service) presentHTTP(ctx context.Context, a appstore.Actor, r Record, all []Record, rows []webspec.HTTPProof) (func() error, error) {
	device := r.Spec.ValidationDeviceID
	groups := map[string]webspec.Plan{}
	for _, row := range rows {
		key, revision, ipv6 := r.ID, r.Revision, false
		for _, site := range all {
			if site.Active.Kind == "site" && site.Active.DeviceID == device && slices.Contains(site.Active.Hosts, row.Host) {
				key, revision, ipv6 = site.ID, site.Applied, site.Active.Ipv6
				break
			}
		}
		p, ok := groups[key]
		if !ok {
			p = webspec.Plan{ID: key, Revision: revision, Gateway: gatewayFor(all, device).Active, Spec: webspec.Spec{Kind: "site", DeviceID: device, TLS: "acme", Ipv6: ipv6}}
		}
		p.Spec.Hosts = append(p.Spec.Hosts, row.Host)
		p.Proofs = append(p.Proofs, row)
		groups[key] = p
	}
	var staged []webspec.Plan
	cleanup := func() error {
		op, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
		defer cancel()
		var err error
		for _, p := range staged {
			if out, e := s.sendPlan(op, a, p, "clearProof"); e != nil || out.Content != "ready" {
				err = errIssue
			}
		}
		return err
	}
	for _, p := range groups {
		staged = append(staged, p)
		if out, e := s.sendPlan(ctx, a, p, "proof"); e != nil || out.Content != "ready" {
			return cleanup, errIssue
		}
	}
	return cleanup, nil
}
