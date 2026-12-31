package ingress

import (
	"context"
	"encoding/json"
	"time"

	"solomast/internal/appstore"
	"solomast/internal/devices"
	"solomast/internal/platform/apperr"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/webspec"
)

// RenewDue ignores superseded jobs, including jobs for a site that has been stopped.
func (s *Service) RenewDue(ctx context.Context, ws id.WorkspaceID, site string, due time.Time) error {
	actor := appstore.Actor{Workspace: ws}
	all, err := s.Store.List(ctx, actor)
	if err != nil {
		return err
	}
	r := find(all, site)
	if r.ID == "" || r.TLSRetry == nil || r.TLSRetry.UnixMicro() != due.UnixMicro() {
		return nil
	}
	if r.Operation != "" {
		return Conflict()
	}
	actor.User, err = id.ParseUser(r.TLSOwner)
	if err != nil {
		return err
	}
	// Write checks that this owner still has administrator rights before touching the host.
	if r.Spec.Kind == "certificate" && r.Spec.Type == "acme" && r.Spec.AutoRenew {
		actor.Name = "SoloMast"
		_, err = s.manage(ctx, actor, Change{Action: "renew"}, r, all)
		return err
	}
	if r.Applied == 0 || r.Active.TLS != "acme" || !r.Active.AutoRenew {
		return nil
	}
	_, err = s.operate(ctx, actor, "renew", r, all)
	return err
}

func (s *Service) sendPlan(ctx context.Context, a appstore.Actor, p webspec.Plan, action string) (proto.Frame, error) {
	data, err := json.Marshal(p)
	if err != nil || len(data) > 1200<<10 {
		return proto.Frame{}, invalid()
	}
	return s.Apps.Fleet.Operate(ctx, devices.Key{Workspace: a.Workspace.String(), ID: p.Spec.DeviceID}, proto.Frame{Action: "hosting", RootAccess: true, Target: p.ID, Destination: action, Data: data})
}

// Validation is scoped to an already reserved site. The public webroot never receives private keys.
func (s *Service) obtain(ctx context.Context, a appstore.Actor, p *webspec.Plan, renewing *time.Time) (time.Time, time.Time, error) {
	proof := webspec.Plan{ID: p.ID, Revision: p.Revision, Gateway: p.Gateway, Spec: webspec.Spec{Kind: "site", DeviceID: p.Spec.DeviceID, TLS: "acme", Hosts: p.Spec.Hosts, Ipv6: p.Spec.Ipv6}}
	present := func(rows []webspec.HTTPProof) error {
		proof.Proofs = rows
		reply, err := s.sendPlan(ctx, a, proof, "proof")
		if err != nil || reply.Content != "ready" {
			return errIssue
		}
		return nil
	}
	order, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	expiry, due, err := s.prepareCertificate(order, a, p, renewing, present)
	if len(proof.Proofs) != 0 {
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
		defer stop()
		proof.Proofs = nil
		reply, e := s.sendPlan(cleanup, a, proof, "clearProof")
		if e != nil || reply.Content != "ready" {
			err = errIssue
		}
	}
	return expiry, due, err
}

func (r *Record) activatedTLS(a appstore.Actor, spec webspec.Spec, expiry, due time.Time) {
	r.TLSOwner = a.User.String()
	r.TLSExpires = &expiry
	r.TLSState = "valid"
	if spec.AutoRenew {
		// Reapplying the same certificate must leave just one outstanding timer.
		r.Schedule = r.TLSRetry == nil || r.TLSRetry.UnixMicro() != due.UnixMicro()
		r.TLSRetry = &due
	} else {
		r.TLSRetry = nil
	}
}

func (s *Service) finish(ctx context.Context, a appstore.Actor, r Record) error {
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return s.Store.Write(finish, a, nil, r, "finish")
}

func (s *Service) tlsFailure(ctx context.Context, a appstore.Actor, r Record, renew bool) error {
	r.TLSState = "failed"
	if renew && r.Active.AutoRenew {
		at := time.Now().UTC().Add(6 * time.Hour)
		r.TLSRetry = &at
		r.Schedule = true
	}
	if err := s.finish(ctx, a, r); err != nil {
		return err
	}
	return apperr.Conflict("HOSTING_ACME", "Certificate validation or activation failed. Check DNS and port 80 before trying again.")
}
