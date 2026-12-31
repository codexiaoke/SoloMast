package access

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// EntryChange keeps value replacement separate from changes to labels and rights.
type EntryChange struct {
	ItemMetadata
	ID, ProjectID, Action string
	Revision              int
	Fields                map[string]string
}

// RotationCheck verifies all existing connection targets before publishing a new version.
type RotationCheck func(context.Context, VaultActor, *Record, map[string]string) error

func validFields(i ItemMetadata, f map[string]string) bool {
	required := map[string][]string{
		"login": {"username", "password"}, "database": {"username", "password"}, "access": {"accessId", "secret"},
		"token": {"token"}, "api": {"token"}, "ssh": {"privateKey"}, "certificate": {"certificate", "privateKey"},
		"note": {"note"}, "generic": {"value"},
	}
	names, ok := required[i.Kind]
	if !ok || len(f) > 24 {
		return false
	}
	for _, name := range names {
		if strings.TrimSpace(f[name]) == "" {
			return false
		}
	}
	for k, val := range f {
		if len(k) > 90 || strings.TrimSpace(k) == "" || len(val) > 65536 {
			return false
		}
	}
	if raw := f["url"]; raw != "" {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return false
		}
	}
	switch i.Provider {
	case "":
		return i.Revealable
	case "tencent":
		return i.Kind == "access" && !strings.ContainsAny(f["accessId"]+f["secret"], " \t\r\n")
	case "cloudflare", "github":
		return (i.Kind == "token" || i.Kind == "api") && !strings.ContainsAny(f["token"], " \t\r\n")
	default:
		return false
	}
}

func validMetadata(i ItemMetadata) bool {
	if strings.TrimSpace(i.Name) == "" || len([]rune(i.Name)) > 80 || len([]rune(i.Folder)) > 60 || strings.ContainsAny(i.Name+i.Folder, "\r\n\x00") {
		return false
	}
	if i.Expires != "" {
		if _, err := time.Parse(time.DateOnly, i.Expires); err != nil {
			return false
		}
	}
	return true
}

func (r Record) available(now time.Time) bool {
	return !r.Disabled && !r.Trashed && (r.Expires == "" || r.Expires >= now.UTC().Format(time.DateOnly))
}

// Change commits metadata, encrypted contents and audit together, with a revision fence after remote checks.
func (v *Vault) Change(ctx context.Context, a VaultActor, in EntryChange, verify RotationCheck) (string, error) {
	if err := v.RequireUnlocked(ctx, a); err != nil {
		return "", err
	}
	var r Record
	if in.Action == "create" {
		if !validMetadata(in.ItemMetadata) || !isValidSecretScope(SecretScope(in.Scope)) ||
			(in.Scope == "project" || in.Scope == "environment") != (in.ProjectID != "") ||
			(in.Scope == "environment") != (in.Environment != "") {
			return "", invalidVault()
		}
		r.ID = id.NewSecret().String()
		r.OwnerID = a.UserID.String()
		r.ProjectID = in.ProjectID
		r.ItemMetadata = in.ItemMetadata
		r.Grants = []Grant{}
		r.Disabled = false
		r.Trashed = false
	} else {
		var err error
		r, err = v.get(ctx, a, in.ID)
		if err != nil {
			return "", err
		}
		if !r.CanManage {
			return "", deniedVault()
		}
		if r.Revision != in.Revision {
			return "", VaultConflict()
		}
		if r.Trashed && in.Action != "restore" && in.Action != "purge" {
			return "", invalidVault()
		}
		switch in.Action {
		case "favorite":
			r.Favorite = !r.Favorite
		case "edit":
			r.Name = in.Name
			r.Folder = in.Folder
			r.Expires = in.Expires
			if !validMetadata(r.ItemMetadata) {
				return "", invalidVault()
			}
		case "rotate":
			if r.Disabled {
				return "", deniedVault()
			}
		case "disable", "enable":
			r.Disabled = in.Action == "disable"
		case "trash":
			r.Trashed = true
		case "restore", "purge":
			if !r.Trashed || r.OwnerID != a.UserID.String() {
				return "", deniedVault()
			}
			r.Trashed = false
		case "grant":
			if r.Scope == "personal" || r.OwnerID != a.UserID.String() || len(in.Grants) > 200 {
				return "", deniedVault()
			}
			seen := map[string]bool{}
			for _, g := range in.Grants {
				uid, e := id.ParseUser(g.UserID)
				if e != nil || g.UserID == r.OwnerID || seen[g.UserID] || (!r.Revealable && g.View) || (r.Provider == "" && g.Use) || v.access.CanReadWorkspace(ctx, uid, a.Workspace) != nil {
					return "", invalidVault()
				}
				seen[g.UserID] = true
			}
			r.Grants = append([]Grant{}, in.Grants...)
		default:
			return "", invalidVault()
		}
	}
	if in.Action == "rotate" || in.Action == "create" {
		if !validFields(r.ItemMetadata, in.Fields) {
			return "", invalidVault()
		}
		raw, err := json.Marshal(in.Fields)
		if err != nil || len(raw) > 128<<10 {
			return "", invalidVault()
		}
		if in.Action == "rotate" && r.Provider != "" {
			if verify == nil {
				return "", deniedVault()
			}
			if err := verify(ctx, a, &r, in.Fields); err != nil {
				return "", err
			}
		}
		r.Ciphertext, err = v.access.cipher.Encrypt(string(raw), vaultAAD(a, r.ID))
		if err != nil {
			return "", err
		}
	}
	return r.ID, v.store.WriteVault(ctx, a, in.Action, r)
}

func vaultAAD(a VaultActor, key string) string { return a.Workspace.String() + ":" + key + ":vault" }

func (v *Vault) open(ctx context.Context, a VaultActor, r Record, verb string) (map[string]string, error) {
	raw, err := v.access.cipher.Decrypt(r.Ciphertext, vaultAAD(a, r.ID))
	if err != nil {
		return nil, err
	}
	var fields map[string]string
	if err = json.Unmarshal([]byte(raw), &fields); err != nil {
		return nil, err
	}
	if err = v.access.RecordAudit(ctx, a.Event("vault", r.ID, verb, AuditResultSuccess)); err != nil {
		return nil, err
	}
	return fields, nil
}

// Reveal discloses one explicitly readable entry only after a fresh session and grant check.
func (v *Vault) Reveal(ctx context.Context, a VaultActor, key string, revision int) (map[string]string, error) {
	if err := v.RequireUnlocked(ctx, a); err != nil {
		return nil, err
	}
	r, err := v.get(ctx, a, key)
	if err != nil {
		return nil, err
	}
	if !r.CanView || r.Trashed || r.Disabled {
		return nil, deniedVault()
	}
	if revision != r.Revision {
		return nil, VaultConflict()
	}
	return v.open(ctx, a, r, "reveal")
}

// ConnectionCredential resolves only service-bound credentials within the granted project and environment.
func (v *Vault) ConnectionCredential(ctx context.Context, a VaultActor, key, project, environment string, read bool) (VaultEntry, map[string]string, error) {
	if err := v.access.CanReadWorkspace(ctx, a.UserID, a.Workspace); err != nil {
		return VaultEntry{}, nil, err
	}
	r, err := v.get(ctx, a, key)
	if err != nil {
		return VaultEntry{}, nil, err
	}
	if !r.CanUse || !r.available(v.access.clock.Now()) || r.ProjectID != "" && r.ProjectID != project || r.Environment != "" && r.Environment != environment {
		return VaultEntry{}, nil, apperr.Forbidden("CONNECTION_SCOPE", "Credential is unavailable for this scope.")
	}
	if err := v.CheckTarget(ctx, a, project, environment); err != nil {
		return VaultEntry{}, nil, err
	}
	if !read {
		return r.VaultEntry, nil, nil
	}
	fields, err := v.open(ctx, a, r, "use")
	return r.VaultEntry, fields, err
}

// CheckTarget revalidates the selected scope before probing a connection or its replacement.
func (v *Vault) CheckTarget(ctx context.Context, a VaultActor, project, environment string) error {
	if project == "" && environment == "" {
		return nil
	}
	ok, err := v.store.ValidVaultTarget(ctx, a, project, environment)
	if err != nil {
		return err
	}
	if !ok {
		return apperr.InvalidArgument("VAULT_TARGET", "Invalid project or environment.")
	}
	return nil
}
