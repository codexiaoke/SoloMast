// Package pgstore persists masked application revisions and encrypted credentials.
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
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/pgdb"
)

// Store shares the access audit writer with other panel operations.
type Store struct {
	Pool  *pgxpool.Pool
	Audit func(context.Context, pgx.Tx, access.AuditEntry) error
}

func (s *Store) change(ctx context.Context, a appstore.Actor, action, target string, fn func(pgx.Tx) error) error {
	err := pgdb.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		// Recheck and lock the grant after remote fetch or preview before reserving work.
		if action != "finish" {
			var owner bool
			err := tx.QueryRow(ctx, `SELECT m.role='owner' AND u.role='super_admin' AND u.is_active FROM access.workspace_members m JOIN access.users u ON u.id=m.user_id WHERE m.workspace_id=$1 AND m.user_id=$2 FOR SHARE OF m,u`, a.Workspace, a.User).Scan(&owner)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !owner {
				return apperr.Forbidden("APP_OWNER", "Owner access required.")
			}
			if err != nil {
				return err
			}
		}
		if err := fn(tx); err != nil {
			return err
		}
		return s.Audit(ctx, tx, access.AuditEntry{WorkspaceID: a.Workspace, ActorID: a.User, TargetType: "application", TargetID: target, Action: "app." + action, Result: access.AuditResultSuccess})
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return appstore.Conflict()
	}
	return err
}

func changed(res pgconn.CommandTag, err error) error {
	if err == nil && res.RowsAffected() != 1 {
		return appstore.Conflict()
	}
	return err
}

// Sources returns only workspace sources, including detached local imports.
func (s *Store) Sources(ctx context.Context, a appstore.Actor) ([]appstore.Source, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,name,kind,url,credential,releases,revision,updated_at FROM appstore.sources WHERE workspace_id=$1 ORDER BY name`, a.Workspace)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (appstore.Source, error) {
		var src appstore.Source
		var at time.Time
		err := row.Scan(&src.ID, &src.Name, &src.Kind, &src.URL, &src.Credential, &src.Releases, &src.Revision, &at)
		src.UpdatedAt = at.UTC().Format(time.RFC3339)
		return src, err
	})
}

// Source replaces a complete validated catalog in one transaction.
func (s *Store) Source(ctx context.Context, a appstore.Actor, action string, v appstore.Source) error {
	return s.change(ctx, a, action, v.ID, func(tx pgx.Tx) error {
		switch action {
		case "forget":
			return changed(tx.Exec(ctx, `DELETE FROM appstore.sources WHERE workspace_id=$1 AND id=$2 AND revision=$3`, a.Workspace, v.ID, v.Revision))
		case "sync":
			return changed(tx.Exec(ctx, `UPDATE appstore.sources SET releases=$4,revision=revision+1,updated_at=now() WHERE workspace_id=$1 AND id=$2 AND revision=$3`, a.Workspace, v.ID, v.Revision, v.Releases))
		default:
			return changed(tx.Exec(ctx, `INSERT INTO appstore.sources(workspace_id,id,name,kind,url,credential,releases) VALUES ($1,$2,$3,$4,$5,$6,$7)`, a.Workspace, v.ID, v.Name, v.Kind, v.URL, v.Credential, v.Releases))
		}
	})
}

// Instances includes only the current revision so history size does not affect browsing.
func (s *Store) Instances(ctx context.Context, a appstore.Actor) ([]appstore.Instance, error) {
	rows, err := s.Pool.Query(ctx, `SELECT i.id,i.device_id,i.name,i.source_id,i.source_name,i.app,i.locked,i.state,i.generation,
 r.revision,r.author,r.created_at,r.release,r.compose,r.params,r.secrets FROM appstore.instances i
 JOIN appstore.revisions r ON r.workspace_id=i.workspace_id AND r.instance_id=i.id AND r.revision=i.revision
 WHERE i.workspace_id=$1 AND i.state<>'removed' ORDER BY i.updated_at DESC`, a.Workspace)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (appstore.Instance, error) {
		var i appstore.Instance
		r := &i.Current
		var at time.Time
		err := row.Scan(&i.ID, &i.DeviceID, &i.Name, &i.SourceID, &i.SourceName, &i.App, &i.Locked, &i.State, &i.Generation, &r.Revision, &r.Author, &at, &r.Release, &r.Compose, &r.Params, &r.Secrets)
		r.CreatedAt = at.UTC().Format(time.RFC3339)
		return i, err
	})
}

// History deliberately omits even the encrypted secret payload.
func (s *Store) History(ctx context.Context, a appstore.Actor, key string) ([]appstore.Revision, error) {
	rows, err := s.Pool.Query(ctx, `SELECT revision,author,created_at,release,compose,params FROM appstore.revisions WHERE workspace_id=$1 AND instance_id=$2 ORDER BY revision DESC`, a.Workspace, key)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (appstore.Revision, error) {
		var r appstore.Revision
		var at time.Time
		err := row.Scan(&r.Revision, &r.Author, &at, &r.Release, &r.Compose, &r.Params)
		r.CreatedAt = at.UTC().Format(time.RFC3339)
		return r, err
	})
}

func save(ctx context.Context, tx pgx.Tx, a appstore.Actor, i appstore.Instance) error {
	r := i.Current
	return changed(tx.Exec(ctx, `INSERT INTO appstore.revisions(workspace_id,instance_id,revision,author,release,compose,params,secrets)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, a.Workspace, i.ID, r.Revision+1, a.Name, r.Release, r.Compose, r.Params, r.Secrets))
}

// Reserve uses a generation and a bounded lease, allowing inspection after a crashed panel.
func (s *Store) Reserve(ctx context.Context, a appstore.Actor, action string, i appstore.Instance) error {
	return s.change(ctx, a, action, i.ID, func(tx pgx.Tx) error {
		if i.Generation == 0 {
			if err := changed(tx.Exec(ctx, `INSERT INTO appstore.instances(workspace_id,id,device_id,name,source_id,source_name,app,state,generation,revision)
 VALUES($1,$2,$3,$4,$5,$6,$7,'busy',1,1)`, a.Workspace, i.ID, i.DeviceID, i.Name, i.SourceID, i.SourceName, i.App)); err != nil {
				return err
			}
			return save(ctx, tx, a, i)
		}
		switch action {
		case "reveal":
			return changed(tx.Exec(ctx, `SELECT 1 FROM appstore.instances WHERE workspace_id=$1 AND id=$2 AND generation=$3 AND state NOT IN ('removed','busy') FOR SHARE`, a.Workspace, i.ID, i.Generation))
		case "lock", "unlock":
			return changed(tx.Exec(ctx, `UPDATE appstore.instances SET locked=$4,generation=generation+1 WHERE workspace_id=$1 AND id=$2 AND generation=$3 AND state NOT IN ('removed','busy')`, a.Workspace, i.ID, i.Generation, action == "lock"))
		default:
			return changed(tx.Exec(ctx, `UPDATE appstore.instances SET state='busy',generation=generation+1,updated_at=now() WHERE workspace_id=$1 AND id=$2 AND generation=$3 AND state<>'removed' AND (state<>'busy' OR ($4 AND updated_at<now()-interval '5 minutes'))`, a.Workspace, i.ID, i.Generation, action == "inspect"))
		}
	})
}

// Finish only advances configuration history after a confirmed redeployment.
func (s *Store) Finish(ctx context.Context, a appstore.Actor, i appstore.Instance, advance bool) error {
	return s.change(ctx, a, "finish", i.ID, func(tx pgx.Tx) error {
		if advance {
			if err := save(ctx, tx, a, i); err != nil {
				return err
			}
		}
		return changed(tx.Exec(ctx, `UPDATE appstore.instances SET state=$4,updated_at=now(),
 placement_confirmed_at=CASE
   WHEN $4 IN ('running','stopped','degraded','backup_failed') THEN now()
   WHEN $4 IN ('missing','removed') THEN NULL
   ELSE placement_confirmed_at END,
 revision=revision+CASE WHEN $5 THEN 1 ELSE 0 END,generation=generation+1
 WHERE workspace_id=$1 AND id=$2 AND generation=$3 AND state='busy'`, a.Workspace, i.ID, i.Generation+1, i.State, advance))
	})
}
