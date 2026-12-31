// Package connections manages service bindings without persisting credentials in connection records.
package connections

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"solomast/internal/access"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// Check reports only a capability and an observed outcome.
type Check struct{ Capability, State string }

// Settings stores the fixed adapter, selected capability and tested revision.
type Settings struct {
	Provider, Service, Target, ProjectID, Environment string
	Disabled                                          bool
	Checked                                           string
	Checks                                            []Check
	CredentialRevision                                int
}

// Link references exactly one protected credential.
type Link struct {
	Settings
	ID, Name, SecretID, OwnerID string
	Revision                    int
	History                     []access.VaultEvent
}

// Change describes an explicit operation on a connection.
type Change struct {
	ID, Action, Name, SecretID, Service, Target, ProjectID, Environment string
	Revision                                                            int
}

// Store owns the links and their revision checks.
type Store interface {
	List(context.Context, access.VaultActor, string) ([]Link, error)
	Write(context.Context, access.VaultActor, string, Link, int) error
}

// Service binds an account to a fixed set of non-mutating probes.
type Service struct {
	Vault *access.Vault
	Store Store
	Probe func(context.Context, Settings, map[string]string) []Check
}

var accountID = regexp.MustCompile("^[a-fA-F0-9]{32}$")

func valid(s Settings) bool {
	switch s.Provider {
	case "tencent":
		return (s.Service == "cloud" || s.Service == "dnspod" || s.Service == "cos") && s.Target == ""
	case "cloudflare":
		return s.Service == "dns" && s.Target == "" || (s.Service == "cloud" || s.Service == "r2") && accountID.MatchString(s.Target)
	case "github":
		return s.Service == "repos" && s.Target == ""
	}
	return false
}

// List returns the actor's bindings, suppressing stale test results after credential changes.
func (s *Service) List(ctx context.Context, a access.VaultActor) ([]Link, error) {
	if err := s.Vault.RequireUnlocked(ctx, a); err != nil {
		return nil, err
	}
	return s.Store.List(ctx, a, "")
}

func invalid() error {
	return apperr.InvalidArgument("CONNECTION_INVALID", "Invalid service or target.")
}

// Apply checks grants before reading credentials and never follows a user-supplied endpoint.
func (s *Service) Apply(ctx context.Context, a access.VaultActor, c Change) (string, error) {
	links, err := s.List(ctx, a)
	if err != nil {
		return "", err
	}
	l := Link{ID: id.NewConnection(), OwnerID: a.UserID.String()}
	if c.ID != "" {
		for _, x := range links {
			if x.ID == c.ID {
				l = x
				break
			}
		}
		if l.ID != c.ID || l.Revision != c.Revision {
			return "", access.VaultConflict()
		}
	} else if c.Action != "save" {
		return "", invalid()
	}
	var rev int
	switch c.Action {
	case "save":
		name := strings.TrimSpace(c.Name)
		if name == "" || len([]rune(name)) > 80 || strings.ContainsAny(name, "\x00\r\n") {
			return "", invalid()
		}
		entry, _, e := s.Vault.ConnectionCredential(ctx, a, c.SecretID, c.ProjectID, c.Environment, false)
		if e != nil {
			return "", e
		}
		l.Name = name
		l.SecretID = entry.ID
		rev = entry.Revision
		l.Settings = Settings{Provider: entry.Provider, Service: c.Service, Target: c.Target, ProjectID: c.ProjectID, Environment: c.Environment, Disabled: l.Disabled, Checks: []Check{}}
		if !valid(l.Settings) {
			return "", invalid()
		}
	case "check", "enable":
		if c.Action == "check" && l.Disabled {
			return "", apperr.Conflict("CONNECTION_DISABLED", "Connection disabled.")
		}
		entry, fields, e := s.Vault.ConnectionCredential(ctx, a, l.SecretID, l.ProjectID, l.Environment, true)
		if e != nil {
			return "", e
		}
		if entry.Provider != l.Provider || !valid(l.Settings) {
			return "", invalid()
		}
		rev = entry.Revision
		l.Disabled = false
		l.CredentialRevision = rev
		l.Checks = s.Probe(ctx, l.Settings, fields)
		l.Checked = time.Now().UTC().Format(time.RFC3339)
	case "disable":
		l.Disabled = true
		l.Checks = []Check{}
		l.Checked = ""
	case "remove":
	default:
		return "", invalid()
	}
	return l.ID, s.Store.Write(ctx, a, c.Action, l, rev)
}

// VerifyRotation rejects a replacement that cannot read every active, bound service.
func (s *Service) VerifyRotation(ctx context.Context, a access.VaultActor, r *access.Record, fields map[string]string) error {
	links, err := s.Store.List(ctx, a, r.ID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for _, l := range links {
		r.CheckedBindings = append(r.CheckedBindings, l.ID+":"+strconv.Itoa(l.Revision))
		if l.Disabled {
			continue
		}
		if l.Provider != r.Provider || !valid(l.Settings) {
			return invalid()
		}
		if err := s.Vault.CheckTarget(ctx, a, l.ProjectID, l.Environment); err != nil {
			return err
		}
		checks := s.Probe(ctx, l.Settings, fields)
		if len(checks) == 0 {
			return invalid()
		}
		for _, c := range checks {
			if c.State != "ok" {
				return apperr.Conflict("VAULT_ROTATION_FAILED", "Credential did not pass the required checks.")
			}
		}
	}
	return nil
}
