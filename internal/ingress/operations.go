package ingress

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"solomast/internal/appstore"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/driftprobe"
	"solomast/internal/platform/id"
	"solomast/internal/platform/webspec"
)

func gatewayFor(all []Record, device string) Record {
	for _, r := range all {
		if r.Spec.Kind == "gateway" && r.Spec.DeviceID == device {
			return r
		}
	}
	return Record{}
}

func (s *Service) plan(ctx context.Context, a appstore.Actor, r Record, all []Record, strict bool) (webspec.Plan, error) {
	if r.Spec.Kind == "site" {
		if err := s.hydrate(ctx, a, &r); err != nil {
			return webspec.Plan{}, err
		}
	}
	v := r.Spec
	p := webspec.Plan{ID: r.ID, Revision: r.Revision, Spec: v}
	if v.Kind != "site" {
		return p, nil
	}
	g := gatewayFor(all, v.DeviceID)
	p.Gateway = g.Spec
	if strict && g.ID != "" && (g.Applied != g.Revision || g.State != "running") {
		return p, linked()
	}
	if p.Gateway.Kind == "" {
		if strict {
			return p, apperr.Conflict("HOSTING_GATEWAY", "Configure and start a gateway on this server.")
		}
		p.Gateway = webspec.Spec{Kind: "gateway", Name: "preview", DeviceID: v.DeviceID, Engine: "openresty", Port: 80, HTTPSPort: 443}
	}
	if v.Type == "app" && strict {
		u, _ := url.Parse(v.Target)
		ok, e := s.Apps.HasWebPort(ctx, a, v.DeviceID, v.AppID, u.Port())
		if e != nil {
			return p, e
		}
		if !ok || u.Hostname() != "127.0.0.1" {
			return p, linked()
		}
	}
	if v.Type == "runtime" {
		service := find(all, v.RuntimeID)
		if strict && (service.State != "running" || service.Applied != service.Revision) || v.Target != "http://127.0.0.1:"+strconv.Itoa(service.Spec.Port) {
			return p, linked()
		}
	}
	if v.Type == "child" {
		parent := find(all, v.ParentID)
		if parent.Applied == 0 || parent.Active.Type != "static" {
			return p, linked()
		}
		p.ParentRoot = webspec.Plan{ID: parent.ID, Revision: parent.Applied, Spec: parent.Active}.DocumentRoot()
	}
	var e error
	if v.Username != "" {
		p.Hash, e = s.Cipher.Decrypt(r.Secret, aad(a, r.ID))
		if e != nil {
			return p, e
		}
	}
	if v.TLS == "certificate" {
		cert := find(all, v.CertificateID)
		if cert.ID == "" || cert.Operation != "" || cert.State != "saved" {
			return p, linked()
		}
		if e = s.hydrate(ctx, a, &cert); e != nil {
			return p, e
		}
		p.Certificate = cert.Spec.Pem
		p.Key, e = s.Cipher.Decrypt(cert.Secret, aad(a, cert.ID))
		if e != nil {
			return p, e
		}
	}
	return p, nil
}

func (s *Service) operate(ctx context.Context, a appstore.Actor, action string, r Record, all []Record) (Result, error) {
	result := Result{ID: r.ID}
	v := r.Spec
	if !isDevice(v) {
		return result, invalid()
	}
	p := webspec.Plan{ID: r.ID, Revision: r.Revision, Spec: v}
	var appliedDigest, appliedPorts string
	if action == "preview" || action == "apply" {
		plan, e := s.plan(ctx, a, r, all, action == "apply")
		if e != nil {
			return result, e
		}
		config, e := plan.Render()
		if e != nil {
			return result, apperr.InvalidArgument("HOSTING_CAPABILITY", "Check gateway capabilities and certificate coverage.")
		}
		if action == "preview" {
			if v.Kind == "site" && gatewayFor(all, v.DeviceID).ID == "" {
				config = "# Preview only: OpenResty (80/443)\n" + config
			}
			if plan.Hash != "" {
				config = strings.ReplaceAll(config, plan.Hash, "[redacted]")
			}
			result.Text = config
			return result, nil
		}
		if v.Kind == "site" {
			appliedDigest = driftprobe.Digest([]byte(config))
			appliedPorts = driftprobe.ListenPorts([]byte(config))
		}
		p = plan
	}
	for _, other := range all {
		if other.Spec.DeviceID != v.DeviceID && other.Spec.ValidationDeviceID != v.DeviceID || r.ID == other.ID {
			continue
		}
		if other.Operation != "" && time.Since(other.Updated) < 5*time.Minute {
			return result, Conflict()
		}
		if other.Applied > 0 && other.Spec.Kind == "site" && (action == "stop" || action == "apply") {
			if v.Kind == "gateway" && (action == "stop" || v.Engine != r.Active.Engine || v.Port != r.Active.Port || v.HTTPSPort != r.Active.HTTPSPort) {
				return result, linked()
			}
			if uses(other.Active, r.ID) && (action == "stop" || v.Kind == "runtime" && v.Port != r.Active.Port) {
				return result, linked()
			}
		}
	}
	if r.Applied != 0 && action == "apply" && (v.Engine != r.Active.Engine || v.Mode != r.Active.Mode) {
		return result, linked()
	}
	hosts, e := s.Apps.Fleet.List(ctx, a.Workspace.String())
	if e != nil {
		return result, e
	}
	ready := false
	for _, h := range hosts {
		if h.ID == v.DeviceID && h.Online && h.Snapshot.Apps && !h.Snapshot.Paused {
			ready = true
		}
	}
	if !ready {
		return result, apperr.Conflict("HOSTING_HOST", "Check server connection and application controls.")
	}
	if action == "apply" {
		if _, err := s.checkPorts(ctx, a, v, r.Active, false); err != nil {
			return result, err
		}
	}
	if action == "renew" {
		g := gatewayFor(all, v.DeviceID)
		if r.Applied == 0 || r.Active.TLS != "acme" || g.Applied == 0 || g.Active.Port != 80 || g.Active.Engine == "caddy" {
			return result, linked()
		}
		p.Spec, p.Revision, p.Gateway = r.Active, r.Applied, g.Active
	} else if action != "apply" {
		p.Spec = webspec.Spec{Kind: v.Kind, DeviceID: v.DeviceID}
	}
	if action != "logs" {
		r.Operation = id.NewOperation().String()
		if e = s.Store.Write(ctx, a, all, r, action); e != nil {
			return result, e
		}
	}
	// Keep the acknowledgement even if the operator closes the tab.
	op, cancel := context.WithTimeout(context.WithoutCancel(ctx), 265*time.Second)
	defer cancel()
	var expires, due time.Time
	if p.Spec.TLS == "acme" {
		var renewing *time.Time
		if action == "renew" {
			renewing = r.TLSExpires
		}
		expires, due, e = s.obtain(op, a, &p, renewing)
		if e != nil {
			return result, s.tlsFailure(ctx, a, r, action == "renew")
		}
	}
	out, dispatch := s.sendPlan(op, a, p, action)
	if action == "renew" {
		if dispatch != nil || out.Content != "ready" {
			return result, s.tlsFailure(ctx, a, r, true)
		}
		r.activatedTLS(a, p.Spec, expires, due)
		result.State = "renewed"
		return result, s.finish(ctx, a, r)
	}
	if action == "logs" {
		result.Text = out.Content
		return result, dispatch
	}
	switch out.Content {
	case "running":
		n, err := strconv.Atoi(out.Revision)
		if err != nil || n <= 0 || n > r.Revision || action == "apply" && n != r.Revision {
			r.State = "unknown"
		} else {
			r.Applied = n
			r.State = "running"
		}
	case "stopped", "missing":
		r.State = out.Content
		r.Applied = 0
	case "failed", "conflict", "invalid", "unavailable":
		r.State = out.Content
	default:
		r.State = "unknown"
	}
	if r.Applied == 0 || action == "apply" && r.State == "running" {
		r.AppliedDigest, r.AppliedPorts = appliedDigest, appliedPorts
		r.Info.Installed = ""
		if r.Applied > 0 && p.Spec.TLS == "certificate" {
			r.Info.Installed = find(all, p.Spec.CertificateID).Spec.Fingerprint
			r.event("deployed")
		}
	}
	if action == "apply" && r.State == "running" && p.Spec.TLS == "acme" {
		r.activatedTLS(a, p.Spec, expires, due)
	} else if r.State == "stopped" || r.State == "missing" || action == "apply" && r.State == "running" {
		r.TLSOwner, r.TLSExpires, r.TLSRetry, r.TLSState = "", nil, nil, ""
	}
	if e = s.finish(ctx, a, r); e != nil {
		return result, e
	}
	result.State = r.State
	return result, dispatch
}
