package httpapi

import (
	"context"
	"encoding/json"
	"time"

	"solomast/internal/connections"
	api "solomast/internal/httpapi/generated"
	"solomast/internal/ingress"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func publicHosting(rows []ingress.Record, compact bool) ([]api.HostingRecord, error) {
	out := make([]api.HostingRecord, 0, len(rows))
	for _, r := range rows {
		if compact {
			r.Spec.Content = ""
			r.Spec.Pem = ""
		}
		data, err := json.Marshal(r.Spec)
		if err != nil {
			return nil, err
		}
		var spec api.HostingSpec
		if err = json.Unmarshal(data, &spec); err != nil {
			return nil, err
		}
		if r.Operation != "" {
			r.State = "busy"
			if time.Since(r.Updated) > 5*time.Minute {
				r.State = "unknown"
			}
		}
		var expires string
		var hosts []string
		if r.TLSExpires != nil {
			expires = r.TLSExpires.UTC().Format(time.RFC3339)
			hosts = r.Active.Hosts
		}
		var renewAt string
		if r.TLSRetry != nil {
			renewAt = r.TLSRetry.UTC().Format(time.RFC3339)
		}
		out = append(out, api.HostingRecord{ActiveCertificateId: r.Active.CertificateID, ActiveDeviceId: r.Active.DeviceID, ActiveTls: r.Active.TLS, ActiveHosts: r.Active.Hosts, Events: r.Info.Events, Challenges: r.Info.Challenges, RenewAt: renewAt, InstalledFingerprint: r.Info.Installed, TlsExpires: expires, TlsState: r.TLSState, TlsHosts: hosts, TlsRenew: r.Active.AutoRenew, Id: r.ID, Spec: spec, Revision: r.Revision, Applied: r.Applied, UpdatedAt: r.Updated.UTC().Format(time.RFC3339), Author: r.Author, State: r.State})
	}
	return out, nil
}

// ListHosting never projects encrypted keys or uploaded files into list responses.
func (h *apiHandler) ListHosting(ctx context.Context, req api.ListHostingRequestObject) (api.ListHostingResponseObject, error) {
	a, e := h.appOwner(ctx, req.WorkspaceId)
	if e != nil {
		return nil, e
	}
	if h.hosting == nil {
		return nil, apperr.Unavailable("HOSTING_DISABLED", "Hosting unavailable.", nil)
	}
	records, e := h.hosting.Store.List(ctx, a)
	if e != nil {
		return nil, e
	}
	rows, e := publicHosting(records, true)
	return api.ListHosting200JSONResponse{Records: rows}, e
}

// ChangeHosting exposes only scoped resource operations to the device owner.
func (h *apiHandler) ChangeHosting(ctx context.Context, req api.ChangeHostingRequestObject) (api.ChangeHostingResponseObject, error) {
	a, e := h.appOwner(ctx, req.WorkspaceId)
	if e != nil {
		return nil, e
	}
	if h.hosting == nil {
		return nil, apperr.Unavailable("HOSTING_DISABLED", "Hosting unavailable.", nil)
	}
	b := req.Body
	c := ingress.Change{Action: string(b.Action), ID: b.Id, Revision: b.Revision, Version: b.Version, PrivateKey: b.PrivateKey, Password: b.Password}
	c.UnlockDNS = func() error {
		actor, err := h.vaultActor(ctx, req.WorkspaceId, true)
		if err != nil {
			return err
		}
		return h.connections.Vault.RequireUnlocked(ctx, actor)
	}
	if b.Spec != nil {
		raw, err := json.Marshal(b.Spec)
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &c.Spec); err != nil {
			return nil, err
		}
		if c.Spec.ProjectID != "" {
			svc, err := h.requireProjectsService()
			if err != nil {
				return nil, err
			}
			key, err := id.ParseProject(c.Spec.ProjectID)
			if err != nil {
				return nil, apperr.InvalidArgument("HOSTING_INVALID", "Invalid project.")
			}
			if _, err = svc.GetProject(ctx, a.User, a.Workspace, key); err != nil {
				return nil, err
			}
		}
	}
	if c.Action == "dnsCreate" && c.Spec.Kind == "domain" {
		actor, err := h.vaultActor(ctx, req.WorkspaceId, true)
		if err != nil {
			return nil, err
		}
		records, err := h.hosting.Store.List(ctx, a)
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			if r.ID != c.ID || r.Spec.Kind != "domain" || c.Revision != r.Revision || r.Spec.Name != c.Spec.Name || len(c.Spec.Hosts) != 1 {
				continue
			}
			state, err := h.connections.AddDNS(ctx, actor, c.Spec.ConnectionID, b.ConnectionRevision, connections.DNSRecord{Zone: r.Spec.Name, Host: c.Spec.Hosts[0], Type: c.Spec.Type, Target: c.Spec.Target})
			if err != nil {
				return nil, err
			}
			return api.ChangeHosting200JSONResponse{Id: c.ID, State: state, History: []api.HostingRecord{}}, nil
		}
		return nil, ingress.Conflict()
	}
	v, e := h.hosting.Change(ctx, a, c)
	if e != nil {
		return nil, e
	}
	rows, e := publicHosting(v.History, false)
	return api.ChangeHosting200JSONResponse{Id: v.ID, State: v.State, Text: v.Text, History: rows}, e
}
