// Package pgstore persists service links with workspace and account boundaries.
package pgstore

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/access"
	"solomast/internal/connections"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/pgdb"
)

// Store receives access-owned operations from the composition root.
type Store struct {
	Pool  *pgxpool.Pool
	Audit func(context.Context, pgx.Tx, access.AuditEntry) error
	Check func(context.Context, pgx.Tx, access.VaultActor) error
}

// List uses a credential filter only for server-side rotation verification.
func (s *Store) List(ctx context.Context, a access.VaultActor, secret string) ([]connections.Link, error) {
	rows, err := s.Pool.Query(ctx, `SELECT l.id,l.name,l.owner_id,l.secret_id,l.revision,l.settings,v.revision,
 COALESCE((SELECT jsonb_agg(r) FROM (SELECT action,coalesce(u.username,'') AS actor,al.created_at AS time
 FROM access.audit_logs al LEFT JOIN access.users u ON al.actor_id=u.id WHERE al.workspace_id=l.workspace_id AND target_type='connection' AND target_id=l.id ORDER BY al.created_at DESC LIMIT 20) r),'[]')
 FROM connections.links l JOIN access.vault_items v ON (l.workspace_id,l.secret_id)=(v.workspace_id,v.id)
 WHERE l.workspace_id=$1 AND (($3='' AND l.owner_id=$2) OR l.secret_id=$3) ORDER BY l.id`, a.Workspace, a.UserID, secret)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (connections.Link, error) {
		var l connections.Link
		var rev int
		err := row.Scan(&l.ID, &l.Name, &l.OwnerID, &l.SecretID, &l.Revision, &l.Settings, &rev, &l.History)
		if l.CredentialRevision != rev {
			l.Checks = []connections.Check{}
			l.Checked = ""
		}
		return l, err
	})
}

// Write serializes on the credential before the binding so a late probe cannot overwrite a revocation.
func (s *Store) Write(ctx context.Context, a access.VaultActor, action string, l connections.Link, rev int) error {
	return pgdb.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := s.Check(ctx, tx, a); err != nil {
			return err
		}
		var version int
		err := tx.QueryRow(ctx, "SELECT revision FROM access.vault_items WHERE workspace_id=$1 AND id=$2 FOR SHARE", a.Workspace, l.SecretID).Scan(&version)
		if errors.Is(err, pgx.ErrNoRows) || rev != 0 && version != rev {
			return access.VaultConflict()
		}
		if err != nil {
			return err
		}
		if rev != 0 && (l.ProjectID != "" || l.Environment != "") {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects.projects WHERE workspace_id=$1 AND id=$2 AND
   ($3='' OR EXISTS(SELECT 1 FROM projects.environment_services WHERE workspace_id=$1 AND project_id=$2 AND environment=$3)))`, a.Workspace, l.ProjectID, l.Environment).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return apperr.InvalidArgument("CONNECTION_INVALID", "Invalid project or environment.")
			}
		}
		var n pgconn.CommandTag
		switch {
		case action == "remove":
			n, err = tx.Exec(ctx, "DELETE FROM connections.links WHERE workspace_id=$1 AND owner_id=$2 AND id=$3 AND revision=$4", a.Workspace, a.UserID, l.ID, l.Revision)
		case l.Revision == 0:
			n, err = tx.Exec(ctx, "INSERT INTO connections.links(workspace_id,owner_id,id,name,secret_id,settings) VALUES($1,$2,$3,$4,$5,$6)", a.Workspace, a.UserID, l.ID, l.Name, l.SecretID, l.Settings)
		default:
			n, err = tx.Exec(ctx, "UPDATE connections.links SET name=$5,secret_id=$6,settings=$7,revision=revision+1,updated_at=now() WHERE workspace_id=$1 AND owner_id=$2 AND id=$3 AND revision=$4", a.Workspace, a.UserID, l.ID, l.Revision, l.Name, l.SecretID, l.Settings)
		}
		if e, ok := errors.AsType[*pgconn.PgError](err); ok && e.Code == "23505" {
			return apperr.Conflict("CONNECTION_NAME", "Connection name already used.")
		}
		if err != nil {
			return err
		}
		if n.RowsAffected() != 1 {
			return access.VaultConflict()
		}
		result := access.AuditResultSuccess
		for _, c := range l.Checks {
			if c.State != "ok" && action != "remove" {
				result = access.AuditResultFailed
			}
		}
		return s.Audit(ctx, tx, a.Event("connection", l.ID, action, result))
	})
}
