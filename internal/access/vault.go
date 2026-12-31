package access

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

// VaultActor binds interactive access to an authenticated browser session.
type VaultActor struct {
	Actor
	Workspace id.WorkspaceID
	IP        string
}

// VaultSession describes the independent lock without exposing a verifier.
type VaultSession struct {
	Configured bool
	Unlocked   bool
	Expires    string
}

// VaultStore serializes unlock changes and revision-checked writes with audit events.
type VaultStore interface {
	VaultLock(context.Context, VaultActor) (string, time.Time, error)
	ChangeVaultLock(context.Context, VaultActor, string, string, string, time.Time) error
	ValidVaultTarget(context.Context, VaultActor, string, string) (bool, error)
	VaultCatalog(context.Context, VaultActor) (Inventory, error)
	VaultRecord(context.Context, VaultActor, string) (Record, error)
	WriteVault(context.Context, VaultActor, string, Record) error
}

// Vault is the interactive authority. Machine credentials have a separate use path.
type Vault struct {
	access  *Service
	store   VaultStore
	limiter *LoginRateLimiter
}

// NewVault uses the instance cipher and a dedicated password attempt budget.
func NewVault(service *Service, store VaultStore) *Vault {
	return &Vault{service, store, NewLoginRateLimiter(RateLimitConfig{})}
}

func invalidVault() error { return apperr.InvalidArgument("VAULT_INVALID", "Invalid vault input.") }
func deniedVault() error  { return apperr.Forbidden("VAULT_DENIED", "Vault action not permitted.") }

// VaultConflict prevents overwriting an entry observed before a concurrent change.
func VaultConflict() error {
	return apperr.Conflict("VAULT_CONFLICT", "Vault item changed. Refresh and retry.")
}

func (v *Vault) state(ctx context.Context, a VaultActor) (VaultSession, string, error) {
	if a.SessionID.IsZero() || a.Workspace.IsZero() {
		return VaultSession{}, "", deniedVault()
	}
	if err := v.access.CanReadWorkspace(ctx, a.UserID, a.Workspace); err != nil {
		return VaultSession{}, "", err
	}
	hash, end, err := v.store.VaultLock(ctx, a)
	status := VaultSession{Configured: hash != "", Unlocked: hash != "" && end.After(v.access.clock.Now())}
	if status.Unlocked {
		status.Expires = end.UTC().Format(time.RFC3339Nano)
	}
	return status, hash, err
}

// RequireUnlocked rechecks the session on each disclosure and configuration action.
func (v *Vault) RequireUnlocked(ctx context.Context, a VaultActor) error {
	state, _, err := v.state(ctx, a)
	if err != nil {
		return err
	}
	if !state.Unlocked {
		return apperr.Forbidden("VAULT_LOCKED", "Unlock the vault first.")
	}
	return nil
}

// Session authorizes setup against the login password and changes against the previous vault password.
func (v *Vault) Session(ctx context.Context, a VaultActor, action, password, current, login string) (VaultSession, error) {
	state, old, err := v.state(ctx, a)
	if err != nil {
		return VaultSession{}, err
	}
	hash := old
	now := v.access.clock.Now()
	switch action {
	case "lock":
		if !state.Configured {
			return state, nil
		}
	case "touch":
		if !state.Unlocked {
			return VaultSession{}, apperr.Forbidden("VAULT_LOCKED", "Unlock the vault first.")
		}
	case "setup", "unlock", "change":
		if (action == "setup") == state.Configured {
			return VaultSession{}, VaultConflict()
		}
		if utf8.RuneCountInString(password) < 10 || utf8.RuneCountInString(password) > 128 || utf8.RuneCountInString(current) > 128 || len(login) > 256 {
			return VaultSession{}, invalidVault()
		}
		key := a.UserID.String()
		if ok, _ := v.limiter.Allow(now, a.IP, key); !ok {
			return VaultSession{}, apperr.TooManyRequests("VAULT_WAIT", "Wait before another attempt.")
		}
		test, check := password, old
		var loginHash string
		if action != "unlock" {
			user, e := v.access.store.GetUserByID(ctx, a.UserID)
			if e != nil {
				return VaultSession{}, e
			}
			if action == "setup" {
				test, check = login, user.PasswordHash
			} else {
				test = current
			}
			loginHash = user.PasswordHash
		}
		ok, e := crypto.VerifyPassword(test, check)
		if e != nil {
			return VaultSession{}, e
		}
		if !ok {
			v.limiter.RecordFailure(now, a.IP, key)
			if e := v.access.RecordAudit(ctx, a.Event("vault", key, action, AuditResultDenied)); e != nil {
				return VaultSession{}, e
			}
			return VaultSession{}, apperr.Forbidden("VAULT_PASSWORD", "Incorrect password.")
		}
		v.limiter.Reset(a.IP, key)
		if action != "unlock" {
			// Do not disclose login password reuse until the current credential has been verified.
			same, e := crypto.VerifyPassword(password, loginHash)
			if e != nil {
				return VaultSession{}, e
			}
			if same {
				return VaultSession{}, apperr.InvalidArgument("VAULT_REUSE", "Choose a different vault password.")
			}
			hash, err = crypto.HashPassword(password)
			if err != nil {
				return VaultSession{}, err
			}
		}
	default:
		return VaultSession{}, invalidVault()
	}
	if err = v.store.ChangeVaultLock(ctx, a, action, old, hash, now.Add(5*time.Minute)); err != nil {
		return VaultSession{}, err
	}
	state, _, err = v.state(ctx, a)
	return state, err
}

// Event carries only identifiers, never submitted fields or provider responses.
func (a VaultActor) Event(kind, target, verb string, result AuditResult) AuditEntry {
	return AuditEntry{WorkspaceID: a.Workspace, ActorID: a.UserID, Action: kind + "." + verb, TargetType: kind, TargetID: target, Result: result, IPAddr: a.IP}
}

// Inventory groups visible metadata and valid assignment targets.
type Inventory struct {
	Session VaultSession
	Entries []VaultEntry
	Targets []VaultTarget
	Members []VaultMember
}

// VaultTarget identifies an existing project and its known environments.
type VaultTarget struct {
	ID, Name     string
	Environments []string
}

// VaultMember names an eligible workspace member.
type VaultMember struct{ ID, Name string }

// VaultEvent is the non-sensitive projection of one audit entry.
type VaultEvent struct{ Action, Actor, Time string }

// Grant keeps disclosure, use and administration independent.
type Grant struct {
	UserID            string
	View, Use, Manage bool
}

// ItemMetadata contains only display and authorization data.
type ItemMetadata struct {
	Name, Kind, Scope, Folder, Provider, Environment, Expires string
	Favorite, Disabled, Trashed, Revealable                   bool
	Grants                                                    []Grant
}

// VaultEntry never carries the encrypted or plaintext payload.
type VaultEntry struct {
	ItemMetadata
	ID, OwnerID, ProjectID, Updated string
	Revision                        int
	CanView, CanManage, CanUse      bool
	Usage                           []string
	History                         []VaultEvent
}

// Record is kept inside server-side vault operations.
type Record struct {
	VaultEntry
	Ciphertext      string
	CheckedBindings []string
}

func (i *VaultEntry) visible(user string) bool {
	owner := i.OwnerID == user
	rights := Grant{View: owner, Use: owner, Manage: owner}
	if !owner && i.Scope != "personal" {
		for _, g := range i.Grants {
			if g.UserID == user {
				rights = g
				break
			}
		}
	}
	i.CanView = rights.View && i.Revealable
	i.CanManage = rights.Manage
	i.CanUse = rights.Use && i.Provider != ""
	return owner || i.CanView || i.CanManage || i.CanUse
}

// Inventory omits even item names when the session has expired.
func (v *Vault) Inventory(ctx context.Context, a VaultActor) (Inventory, error) {
	state, _, err := v.state(ctx, a)
	if err != nil || !state.Unlocked {
		return Inventory{Session: state, Entries: []VaultEntry{}, Members: []VaultMember{}, Targets: []VaultTarget{}}, err
	}
	result, err := v.store.VaultCatalog(ctx, a)
	if err != nil {
		return Inventory{}, err
	}
	result.Session = state
	items := []VaultEntry{}
	for _, i := range result.Entries {
		if !i.visible(a.UserID.String()) {
			continue
		}
		if i.OwnerID != a.UserID.String() {
			i.Grants = []Grant{}
			i.History = []VaultEvent{}
			if !i.CanManage {
				i.Usage = []string{}
			}
		}
		items = append(items, i)
	}
	result.Entries = items
	return result, nil
}

func (v *Vault) get(ctx context.Context, a VaultActor, key string) (Record, error) {
	if _, err := id.ParseSecret(key); err != nil {
		return Record{}, invalidVault()
	}
	r, err := v.store.VaultRecord(ctx, a, key)
	if errors.Is(err, ErrNotFound) || err == nil && !r.visible(a.UserID.String()) {
		return Record{}, deniedVault()
	}
	return r, err
}
