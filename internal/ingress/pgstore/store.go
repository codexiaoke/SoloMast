// Package pgstore persists ingress definitions and their device acknowledgements.
package pgstore

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/access"
	"solomast/internal/appstore"
	"solomast/internal/ingress"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/pgdb"
)

// Store writes version and audit events together.
type Store struct {
	Schedule func(context.Context, pgx.Tx, string, string, time.Time) error
	Pool     *pgxpool.Pool
	Audit    func(context.Context, pgx.Tx, access.AuditEntry) error
}

// List excludes file bodies and secrets even when checking publication dependencies.
func (s *Store) List(ctx context.Context, a appstore.Actor) ([]ingress.Record, error) {
	rows, e := s.Pool.Query(ctx, `SELECT r.id,r.state,r.revision,r.applied,r.operation,r.updated_at,v.author,v.spec-'content'-'pem',coalesce(p.spec-'content'-'pem','{}'::jsonb),r.tls_expires,r.tls_state,r.tls_owner,r.tls_retry,r.certificate_info,r.applied_digest,r.applied_ports
 FROM ingress.resources r JOIN ingress.versions v ON (v.workspace_id,v.id,v.revision)=(r.workspace_id,r.id,r.revision)
 LEFT JOIN ingress.versions p ON (p.workspace_id,p.id,p.revision)=(r.workspace_id,r.id,r.applied)
 WHERE r.workspace_id=$1 AND r.state<>'removed' ORDER BY r.updated_at DESC,r.id`, a.Workspace)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ingress.Record, error) {
		var r ingress.Record
		e := row.Scan(&r.ID, &r.State, &r.Revision, &r.Applied, &r.Operation, &r.Updated, &r.Author, &r.Spec, &r.Active, &r.TLSExpires, &r.TLSState, &r.TLSOwner, &r.TLSRetry, &r.Info, &r.AppliedDigest, &r.AppliedPorts)
		return r, e
	})
}

// Versions returns compact metadata unless one exact revision was requested.
func (s *Store) Versions(ctx context.Context, a appstore.Actor, key string, version int) ([]ingress.Record, error) {
	rows, e := s.Pool.Query(ctx, `SELECT id,revision,created_at,author,CASE WHEN $3=0 THEN spec-'content'-'pem' ELSE spec END,CASE WHEN $3=0 THEN '' ELSE encrypted_key END FROM ingress.versions WHERE workspace_id=$1 AND id=$2 AND ($3=0 OR revision=$3) ORDER BY revision DESC LIMIT 100`, a.Workspace, key, version)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ingress.Record, error) {
		var r ingress.Record
		e := row.Scan(&r.ID, &r.Revision, &r.Updated, &r.Author, &r.Spec, &r.Secret)
		return r, e
	})
}

// Write serializes short workspace mutations, without holding a lock across host I/O.
func (s *Store) Write(ctx context.Context, a appstore.Actor, before []ingress.Record, r ingress.Record, action string) error {
	err := pgdb.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		// The workspace row also serializes insertions into an initially empty index.
		var allowed bool
		e := tx.QueryRow(ctx, `SELECT u.role='super_admin' AND u.is_active AND m.role='owner' FROM access.workspaces w JOIN access.workspace_members m ON m.workspace_id=w.id JOIN access.users u ON u.id=m.user_id WHERE w.id=$1 AND u.id=$2 FOR UPDATE OF w FOR SHARE OF m,u`, a.Workspace, a.User).Scan(&allowed)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		finishing := action == "finish" || action == "issued"
		if !finishing && !allowed {
			return apperr.Forbidden("HOSTING_OWNER", "Workspace owner required.")
		}
		if finishing {
			res, err := tx.Exec(ctx, `UPDATE ingress.resources SET state=$4,applied=$5,operation='',updated_at=clock_timestamp(),tls_expires=$6,tls_state=$7,tls_owner=$8,tls_retry=$9,certificate_info=$10,revision=$11,applied_digest=$12,applied_ports=$13 WHERE workspace_id=$1 AND id=$2 AND operation=$3 AND operation<>''`, a.Workspace, r.ID, r.Operation, r.State, r.Applied, r.TLSExpires, r.TLSState, r.TLSOwner, r.TLSRetry, r.Info, r.Revision, r.AppliedDigest, r.AppliedPorts)
			if err != nil {
				return err
			}
			if res.RowsAffected() != 1 {
				return ingress.Conflict()
			}
		} else {
			rows, err := tx.Query(ctx, `SELECT id,updated_at FROM ingress.resources WHERE workspace_id=$1 AND state<>'removed' ORDER BY updated_at DESC,id`, a.Workspace)
			if err != nil {
				return err
			}
			defer rows.Close()
			i := 0
			for rows.Next() {
				var key string
				var at time.Time
				if err = rows.Scan(&key, &at); err != nil {
					return err
				}
				if i >= len(before) || before[i].ID != key || !before[i].Updated.Equal(at) {
					return ingress.Conflict()
				}
				i++
			}
			if err = rows.Err(); err != nil {
				return err
			}
			if i != len(before) {
				return ingress.Conflict()
			}
			_, err = tx.Exec(ctx, `INSERT INTO ingress.resources(workspace_id,id,kind,device_id,name,revision,state,operation,certificate_info,tls_expires,tls_state,tls_owner,tls_retry) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
   ON CONFLICT(workspace_id,id) DO UPDATE SET device_id=$4,name=$5,revision=$6,state=$7,operation=$8,certificate_info=$9,tls_expires=$10,tls_state=$11,tls_owner=$12,tls_retry=$13,updated_at=clock_timestamp()`, a.Workspace, r.ID, r.Spec.Kind, r.Spec.DeviceID, r.Spec.Name, r.Revision, r.State, r.Operation, r.Info, r.TLSExpires, r.TLSState, r.TLSOwner, r.TLSRetry)
			if err != nil {
				return err
			}
		}
		if r.Schedule && r.TLSRetry != nil && s.Schedule != nil {
			if err := s.Schedule(ctx, tx, a.Workspace.String(), r.ID, *r.TLSRetry); err != nil {
				return err
			}
		}
		if action == "save" || action == "restore" || action == "issued" || action == "editCertificate" {
			if _, err := tx.Exec(ctx, `INSERT INTO ingress.versions(workspace_id,id,revision,spec,encrypted_key,author) VALUES($1,$2,$3,$4,$5,$6)`, a.Workspace, r.ID, r.Revision, r.Spec, r.Secret, a.Name); err != nil {
				return err
			}
		}
		if action == "remove" {
			if _, err := tx.Exec(ctx, `DELETE FROM ingress.site_tls WHERE workspace_id=$1 AND site_id=$2`, a.Workspace, r.ID); err != nil {
				return err
			}
		}
		outcome := access.AuditResultSuccess
		if action == "finish" && (r.State == "failed" || r.TLSState == "failed" || r.State == "unknown") {
			outcome = access.AuditResultFailed
		}
		return s.Audit(ctx, tx, access.AuditEntry{WorkspaceID: a.Workspace, ActorID: a.User, TargetType: r.Spec.Kind, TargetID: r.ID, Action: "hosting." + action + "." + r.State, Result: outcome})
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ingress.Conflict()
	}
	return err
}
