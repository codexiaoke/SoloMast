package pgstore

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"solomast/internal/access"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/pgdb"
)

// VaultLock only recognizes a grant bound to this workspace, account and active login.
func (s *Store) VaultLock(ctx context.Context, a access.VaultActor) (string, time.Time, error) {
	var hash string
	var end time.Time
	err := s.pool.QueryRow(ctx, `SELECT p.password_hash,COALESCE(u.expires_at,'epoch')
 FROM access.vault_passwords p LEFT JOIN access.vault_unlocks u ON
 (p.workspace_id,p.user_id)=(u.workspace_id,u.user_id) AND u.session_id=$3
 WHERE p.workspace_id=$1 AND p.user_id=$2`, a.Workspace, a.UserID, a.SessionID).Scan(&hash, &end)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", end, nil
	}
	return hash, end, err
}

// ChangeVaultLock compares the verifier again after expensive password checks done outside the transaction.
func (s *Store) ChangeVaultLock(ctx context.Context, a access.VaultActor, action, old, hash string, end time.Time) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		w, u, session := a.Workspace, a.UserID, a.SessionID
		if action == "setup" {
			_, err := tx.Exec(ctx, "INSERT INTO access.vault_passwords(workspace_id,user_id,password_hash) VALUES($1,$2,$3)", w, u, hash)
			if isUniqueViolation(err) {
				return access.VaultConflict()
			}
			if err != nil {
				return err
			}
		} else {
			var current string
			if err := tx.QueryRow(ctx, "SELECT password_hash FROM access.vault_passwords WHERE workspace_id=$1 AND user_id=$2 FOR UPDATE", w, u).Scan(&current); err != nil {
				return err
			}
			if old != current {
				return access.VaultConflict()
			}
		}
		switch action {
		case "change":
			if _, err := tx.Exec(ctx, "UPDATE access.vault_passwords SET password_hash=$3 WHERE workspace_id=$1 AND user_id=$2", w, u, hash); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "DELETE FROM access.vault_unlocks WHERE workspace_id=$1 AND user_id=$2", w, u); err != nil {
				return err
			}
		case "lock":
			if _, err := tx.Exec(ctx, "DELETE FROM access.vault_unlocks WHERE workspace_id=$1 AND user_id=$2 AND session_id=$3", w, u, session); err != nil {
				return err
			}
		case "touch":
			n, err := tx.Exec(ctx, `UPDATE access.vault_unlocks SET expires_at=$4 WHERE workspace_id=$1 AND user_id=$2 AND session_id=$3 AND expires_at>now()`, w, u, session, end)
			if err != nil {
				return err
			}
			if n.RowsAffected() == 0 {
				return apperr.Forbidden("VAULT_LOCKED", "Unlock the vault first.")
			}
			return nil
		}
		if action != "lock" {
			if _, err := tx.Exec(ctx, `INSERT INTO access.vault_unlocks(workspace_id,user_id,session_id,expires_at) VALUES($1,$2,$3,$4)
    ON CONFLICT (workspace_id,user_id,session_id) DO UPDATE SET expires_at=excluded.expires_at`, w, u, session, end); err != nil {
				return err
			}
		}
		return s.InsertAuditLogTx(ctx, tx, a.Event("vault", u.String(), action, access.AuditResultSuccess))
	})
}

// RequireVaultSession rechecks the lock before committing any delayed result.
func RequireVaultSession(ctx context.Context, tx pgx.Tx, a access.VaultActor) error {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT true FROM access.vault_unlocks v JOIN access.user_sessions s ON v.session_id=s.id AND v.user_id=s.user_id
 WHERE v.workspace_id=$1 AND v.user_id=$2 AND v.session_id=$3 AND v.expires_at>now()
 AND s.revoked_at IS NULL AND s.expires_at>now() FOR SHARE OF v`, a.Workspace, a.UserID, a.SessionID).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.Forbidden("VAULT_LOCKED", "Unlock the vault first.")
	}
	return err
}

// VaultCatalog reads metadata and summaries only. A separate, single-item query fetches ciphertext.
func (s *Store) VaultCatalog(ctx context.Context, a access.VaultActor) (access.Inventory, error) {
	var out access.Inventory
	w := a.Workspace
	rows, err := s.pool.Query(ctx, `SELECT id,owner_id,coalesce(project_id,''),revision,metadata,updated_at,
 ARRAY(SELECT CASE WHEN l.owner_id=$2 OR v.owner_id=$2 THEN l.name ||
 COALESCE(' · '||p.name,'') || COALESCE(' / '||NULLIF(l.settings->>'Environment',''),'')
 ELSE '其他成员的连接' END FROM connections.links l
 LEFT JOIN projects.projects p ON p.workspace_id=l.workspace_id AND p.id=l.settings->>'ProjectID'
 WHERE l.workspace_id=v.workspace_id AND l.secret_id=v.id ORDER BY l.name),
 COALESCE((SELECT jsonb_agg(r) FROM (SELECT action,coalesce(u.username,'') AS actor,al.created_at AS time
 FROM access.audit_logs al LEFT JOIN access.users u ON al.actor_id=u.id WHERE al.workspace_id=v.workspace_id AND target_type='vault' AND target_id=v.id ORDER BY al.created_at DESC LIMIT 20) r),'[]')
 FROM access.vault_items v WHERE workspace_id=$1 AND (owner_id=$2 OR (metadata->>'Scope'<>'personal' AND metadata->'Grants' @> jsonb_build_array(jsonb_build_object('UserID',$2::text))))
 ORDER BY updated_at DESC`, w, a.UserID)
	if err != nil {
		return out, err
	}
	out.Entries, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (access.VaultEntry, error) {
		var i access.VaultEntry
		var at time.Time
		e := row.Scan(&i.ID, &i.OwnerID, &i.ProjectID, &i.Revision, &i.ItemMetadata, &at, &i.Usage, &i.History)
		i.Updated = at.UTC().Format(time.RFC3339)
		return i, e
	})
	if err != nil {
		return out, err
	}
	rows, err = s.pool.Query(ctx, `SELECT p.id,p.name,ARRAY(SELECT DISTINCT e.environment FROM projects.environment_services e
 WHERE e.workspace_id=p.workspace_id AND e.project_id=p.id ORDER BY e.environment)
 FROM projects.projects p WHERE p.workspace_id=$1 ORDER BY p.name`, w)
	if err != nil {
		return out, err
	}
	out.Targets, err = pgx.CollectRows(rows, pgx.RowToStructByPos[access.VaultTarget])
	if err != nil {
		return out, err
	}
	rows, err = s.pool.Query(ctx, `SELECT u.id,u.username FROM access.workspace_members m JOIN access.users u ON u.id=m.user_id
 WHERE m.workspace_id=$1 AND u.is_active ORDER BY u.username`, w)
	if err != nil {
		return out, err
	}
	out.Members, err = pgx.CollectRows(rows, pgx.RowToStructByPos[access.VaultMember])
	return out, err
}

const targetExists = `SELECT EXISTS(SELECT 1 FROM projects.projects p WHERE workspace_id=$1 AND id=$2
    AND ($3='' OR EXISTS(SELECT 1 FROM projects.environment_services e WHERE e.workspace_id=$1 AND e.project_id=$2 AND e.environment=$3)))`

// ValidVaultTarget rejects stale project and environment bindings before contacting a provider.
func (s *Store) ValidVaultTarget(ctx context.Context, a access.VaultActor, project, env string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, targetExists, a.Workspace, project, env).Scan(&ok)
	return ok, err
}

// VaultRecord restricts direct lookups to a single workspace.
func (s *Store) VaultRecord(ctx context.Context, a access.VaultActor, key string) (access.Record, error) {
	var r access.Record
	err := s.pool.QueryRow(ctx, `SELECT id,owner_id,coalesce(project_id,''),revision,metadata,ciphertext
 FROM access.vault_items WHERE workspace_id=$1 AND id=$2`, a.Workspace, key).Scan(&r.ID, &r.OwnerID, &r.ProjectID, &r.Revision, &r.ItemMetadata, &r.Ciphertext)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, access.ErrNotFound
	}
	return r, err
}

// WriteVault keeps the item revision stable while checking dependent service bindings.
func (s *Store) WriteVault(ctx context.Context, a access.VaultActor, action string, r access.Record) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := RequireVaultSession(ctx, tx, a); err != nil {
			return err
		}
		w := a.Workspace
		if action == "create" {
			if r.ProjectID != "" {
				var valid bool
				if err := tx.QueryRow(ctx, targetExists, w, r.ProjectID, r.Environment).Scan(&valid); err != nil {
					return err
				}
				if !valid {
					return apperr.InvalidArgument("VAULT_TARGET", "Invalid project or environment.")
				}
			}
			if _, err := tx.Exec(ctx, `INSERT INTO access.vault_items(workspace_id,id,owner_id,project_id,ciphertext,metadata)
   VALUES($1,$2,$3,NULLIF($4,''),$5,$6)`, w, r.ID, a.UserID, r.ProjectID, r.Ciphertext, r.ItemMetadata); err != nil {
				return err
			}
		} else {
			var revision int
			err := tx.QueryRow(ctx, "SELECT revision FROM access.vault_items WHERE workspace_id=$1 AND id=$2 FOR UPDATE", w, r.ID).Scan(&revision)
			if errors.Is(err, pgx.ErrNoRows) || revision != r.Revision {
				return access.VaultConflict()
			}
			if err != nil {
				return err
			}
			if action == "rotate" && r.Provider != "" {
				var actual []string
				if err = tx.QueryRow(ctx, "SELECT ARRAY(SELECT id||':'||revision::text FROM connections.links WHERE workspace_id=$1 AND secret_id=$2 ORDER BY id)", w, r.ID).Scan(&actual); err != nil {
					return err
				}
				if !slices.Equal(actual, r.CheckedBindings) {
					return access.VaultConflict()
				}
			}
			if action == "trash" || action == "purge" {
				var used bool
				if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM connections.links WHERE workspace_id=$1 AND secret_id=$2)`, w, r.ID).Scan(&used); err != nil {
					return err
				}
				if used {
					return apperr.Conflict("VAULT_IN_USE", "Remove connection bindings first.")
				}
			}
			if action == "purge" {
				_, err = tx.Exec(ctx, "DELETE FROM access.vault_items WHERE workspace_id=$1 AND id=$2", w, r.ID)
			} else {
				_, err = tx.Exec(ctx, `UPDATE access.vault_items SET ciphertext=$3,metadata=$4,revision=revision+1,updated_at=now()
    WHERE workspace_id=$1 AND id=$2`, w, r.ID, r.Ciphertext, r.ItemMetadata)
			}
			if err != nil {
				return err
			}
		}
		return s.InsertAuditLogTx(ctx, tx, a.Event("vault", r.ID, action, access.AuditResultSuccess))
	})
}
