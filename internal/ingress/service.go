// Package ingress manages versioned sites, network entry points and runtime definitions.
package ingress

import (
	"context"
	"net"
	"slices"
	"strings"
	"time"

	"solomast/internal/appstore"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/webspec"
)

// Record keeps an editable revision and the last confirmed device version separate.
type Record struct {
	AppliedDigest, AppliedPorts          string
	Info                                 CertificateInfo
	Schedule                             bool
	ID, State, Author, Secret, Operation string
	TLSExpires, TLSRetry                 *time.Time
	TLSState, TLSOwner                   string
	Revision, Applied                    int
	Updated                              time.Time
	Spec, Active                         webspec.Spec
}

// Change binds a mutation to the version seen by the operator.
type Change struct {
	UnlockDNS                        func() error
	Action, ID, PrivateKey, Password string
	Revision, Version                int
	Spec                             webspec.Spec
}

// Result returns public material only.
type Result struct {
	ID, State, Text string
	History         []Record
}

// Store verifies the observed workspace snapshot before persisting a change.
type Store interface {
	Account(context.Context, appstore.Actor, string, string) (string, error)
	Certificate(context.Context, appstore.Actor, string) (Certificate, error)
	SaveCertificate(context.Context, appstore.Actor, string, Certificate) error
	List(context.Context, appstore.Actor) ([]Record, error)
	Versions(context.Context, appstore.Actor, string, int) ([]Record, error)
	Write(context.Context, appstore.Actor, []Record, Record, string) error
}

// Service shares the owner's authorized app devices and credentials cipher.
type Service struct {
	PresentDNS func(context.Context, appstore.Actor, webspec.Spec, []webspec.HTTPProof) (func() error, error)
	Issue      IssueCertificate
	Store      Store
	Apps       *appstore.Service
	Cipher     *crypto.EnvelopeCipher
}

// Conflict indicates a changed definition, active reservation or duplicate name.
func Conflict() error {
	return apperr.Conflict("HOSTING_CHANGED", "Reload the hosting resources and check for duplicates.")
}

func invalid() error {
	return apperr.InvalidArgument("HOSTING_INVALID", "Check the resource and its settings.")
}
func linked() error {
	return apperr.Conflict("HOSTING_LINK", "Check referenced resources and active sites.")
}
func find(all []Record, key string) Record {
	for _, r := range all {
		if r.ID == key {
			return r
		}
	}
	return Record{}
}
func uses(s webspec.Spec, key string) bool {
	return key != "" && (s.RuntimeID == key || s.ParentID == key || s.CertificateID == key || s.TemplateID == key || s.AccountID == key || s.AuthorityID == key)
}
func isDevice(s webspec.Spec) bool {
	return s.Kind == "site" || s.Kind == "gateway" || s.Kind == "runtime"
}

func checkRefs(all []Record, item Record, remove bool) error {
	s := item.Spec
	for _, r := range all {
		if item.ID == r.ID {
			continue
		}
		if remove && (uses(r.Spec, item.ID) || uses(r.Active, item.ID) || s.Kind == "gateway" && r.Spec.DeviceID == s.DeviceID && r.Applied != 0 && r.Spec.Kind == "site") {
			return linked()
		}
		if s.DeviceID == "" || s.DeviceID != r.Spec.DeviceID || remove {
			continue
		}
		for _, l := range listeners(s) {
			if slices.Contains(listeners(r.Spec), l) || slices.Contains(listeners(r.Active), l) {
				return portTaken()
			}
		}
		if s.Kind == "site" && r.Spec.Kind == "site" {
			for _, t := range []webspec.Spec{r.Spec, r.Active} {
				for _, h := range s.Hosts {
					if slices.Contains(t.Hosts, h) {
						return Conflict()
					}
				}
			}
		}
	}
	if remove {
		return nil
	}
	for kind, ref := range map[string]string{"runtime": s.RuntimeID, "site": s.ParentID, "certificate": s.CertificateID, "template": s.TemplateID, "authority": s.AuthorityID, "acmeAccount": s.AccountID} {
		if ref == "" {
			continue
		}
		r := find(all, ref)
		if r.ID == item.ID || r.Spec.Kind != kind || isDevice(r.Spec) && r.Spec.DeviceID != s.DeviceID || kind == "site" && r.Spec.Type != "static" {
			return linked()
		}
	}
	return nil
}

// Load only the pinned revision so that a concurrent edit cannot change the content being published.
func (s *Service) hydrate(ctx context.Context, a appstore.Actor, item *Record) error {
	rows, err := s.Store.Versions(ctx, a, item.ID, item.Revision)
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return Conflict()
	}
	item.Spec, item.Secret = rows[0].Spec, rows[0].Secret
	return nil
}

// Change validates references at save time and repeats host checks before dispatch.
func (s *Service) Change(ctx context.Context, a appstore.Actor, c Change) (Result, error) {
	if c.Action == "lookup" {
		if c.Spec.Kind != "gateway" || c.Spec.DeviceID == "" || c.Spec.Validate() != nil {
			return Result{}, invalid()
		}
		return s.checkPorts(ctx, a, c.Spec, webspec.Spec{}, true)
	}
	all, err := s.Store.List(ctx, a)
	if err != nil {
		return Result{}, err
	}
	item := find(all, c.ID)
	if c.ID != "" && item.ID == "" || c.ID == "" && c.Action != "save" {
		return Result{}, invalid()
	}
	if c.Action == "history" || c.Action == "detail" {
		v := c.Version
		if c.Action == "history" {
			v = 0
		} else if v == 0 {
			v = item.Revision
		}
		records, e := s.Store.Versions(ctx, a, c.ID, v)
		return Result{ID: c.ID, History: records}, e
	}
	if c.Action == "dns" {
		hosts := item.Spec.Hosts
		if item.Spec.Kind == "domain" {
			hosts = []string{item.Spec.Name}
			if len(c.Spec.Hosts) == 1 {
				h := c.Spec.Hosts[0]
				if h != item.Spec.Name && !strings.HasSuffix(h, "."+item.Spec.Name) {
					return Result{}, invalid()
				}
				hosts = []string{h}
			}
		}
		if len(hosts) == 0 || len(hosts) > 48 {
			return Result{}, invalid()
		}
		timeout, cancel := context.WithTimeout(ctx, 6*time.Second)
		defer cancel()
		lines := []string{}
		for _, h := range hosts {
			if !webspec.Hostname(h) {
				return Result{}, invalid()
			}
			addr, e := net.DefaultResolver.LookupHost(timeout, h)
			if e != nil {
				addr = []string{"—"}
			}
			lines = append(lines, h+"   "+strings.Join(addr, ", "))
		}
		return Result{ID: c.ID, Text: strings.Join(lines, "\n")}, nil
	}
	if item.Revision != c.Revision {
		return Result{}, Conflict()
	}
	if item.Operation != "" && (c.Action != "inspect" && (item.Spec.Kind != "certificate" || c.Action != "issue") || time.Since(item.Updated) <= 5*time.Minute) {
		return Result{}, Conflict()
	}
	if item.Spec.Kind == "certificate" {
		switch c.Action {
		case "issue", "renew", "verify", "editCertificate", "deployCertificate":
			if item.Spec.Validation == "dns" && c.Action != "deployCertificate" && (c.Action != "editCertificate" || c.Spec.AutoRenew) {
				if c.UnlockDNS == nil {
					return Result{}, invalid()
				}
				if err = c.UnlockDNS(); err != nil {
					return Result{}, err
				}
			}
			return s.manage(ctx, a, c, item, all)
		}
	}
	switch c.Action {
	case "restore":
		if item.Spec.Kind == "authority" || item.Spec.Kind == "acmeAccount" || item.Spec.Kind == "certificate" && item.Spec.Type == "acme" {
			return Result{}, invalid()
		}
		if c.Version <= 0 {
			return Result{}, invalid()
		}
		rows, e := s.Store.Versions(ctx, a, c.ID, c.Version)
		if e != nil {
			return Result{}, e
		}
		if len(rows) != 1 {
			return Result{}, invalid()
		}
		c.Spec = rows[0].Spec
		item.Secret = rows[0].Secret
		c.PrivateKey, c.Password = "", ""
		fallthrough
	case "save":
		v := c.Spec
		v.Name = strings.TrimSpace(v.Name)
		if v.Kind == "acmeAccount" {
			v.Name = strings.ToLower(strings.TrimSpace(v.ACMEEmail))
			v.ACMEEmail = v.Name
		}
		if v.Kind == "domain" {
			v.Name = strings.ToLower(v.Name)
		}
		if item.ID == "" {
			item.ID = id.NewHosting()
			item.State = "draft"
		} else if item.Spec.Kind != v.Kind || (item.Applied > 0 || item.State == "unknown") && v.DeviceID != item.Spec.DeviceID {
			return Result{}, invalid()
		}
		if v.Validate() != nil {
			return Result{}, invalid()
		}
		if c.Action == "save" {
			if item.Revision > 0 && v.Username != "" && v.Username == item.Spec.Username && c.Password == "" {
				if err = s.hydrate(ctx, a, &item); err != nil {
					return Result{}, err
				}
			}
			if err = s.protect(ctx, a, &item, &v, c, all); err != nil {
				return Result{}, err
			}
		}
		if v.Kind == "certificate" {
			if v.Type == "acme" {
				item.State = "pending"
			} else {
				item.event("saved")
			}
		}
		item.Spec = v
		item.Revision++
		if err = checkRefs(all, item, false); err != nil {
			return Result{}, err
		}
		if !isDevice(v) && (v.Kind != "certificate" || v.Type != "acme") {
			item.State = "saved"
		}
		if isDevice(v) && item.Applied == 0 && item.State != "saved" && item.State != "unknown" {
			item.State = "draft"
		}
		if v.DeviceID != "" {
			hosts, e := s.Apps.Fleet.List(ctx, a.Workspace.String())
			if e != nil {
				return Result{}, e
			}
			ok := false
			for _, h := range hosts {
				if h.ID == v.DeviceID {
					ok = true
				}
			}
			if !ok {
				return Result{}, linked()
			}
		}
	case "remove":
		if item.Applied != 0 || item.State == "unknown" {
			return Result{}, linked()
		}
		if err = checkRefs(all, item, true); err != nil {
			return Result{}, err
		}
		item.State = "removed"
	case "preview", "apply", "stop", "inspect", "logs", "renew":
		return s.operate(ctx, a, c.Action, item, all)
	default:
		return Result{}, invalid()
	}
	err = s.Store.Write(ctx, a, all, item, c.Action)
	return Result{ID: item.ID, State: item.State}, err
}
