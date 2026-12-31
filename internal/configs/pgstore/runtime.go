package pgstore

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"solomast/internal/configs"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

func stamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func clients(ctx context.Context, tx pgx.Tx, a configs.Actor, p string) ([]configs.Consumer, error) {
	rows, err := tx.Query(ctx, `SELECT id,service_id,environment,service,label,expires_at,last_seen,applied,applied_at,reported,result,reported_at FROM configs.clients
 WHERE workspace_id=$1 AND project_id=$2 ORDER BY id DESC`, a.Workspace, p)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (configs.Consumer, error) {
		var c configs.Consumer
		var expires, seen, applied, reported *time.Time
		err := row.Scan(&c.ID, &c.ServiceID, &c.Environment, &c.Service, &c.Label, &expires, &seen, &c.Applied, &applied, &c.Reported, &c.Result, &reported)
		c.ExpiresAt = stamp(expires)
		c.LastSeen = stamp(seen)
		c.AppliedAt = stamp(applied)
		c.ReportedAt = stamp(reported)
		return c, err
	})
}

// Credential issues a read-only capability tied to the registered location.
// A change of service or environment invalidates this credential on next use.
func (s *Store) Credential(ctx context.Context, a configs.Actor, c configs.Credential) (configs.Issued, error) {
	var result configs.Issued
	if !a.Agent.IsZero() || c.ProjectID == "" {
		return result, configs.Denied()
	}
	err := pgdb.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		idx, err := load(ctx, tx, a, c.ProjectID, true)
		if err != nil {
			return err
		}
		if c.Action == "revoke" {
			n, err := tx.Exec(ctx, "DELETE FROM configs.clients WHERE workspace_id=$1 AND project_id=$2 AND id=$3", a.Workspace, c.ProjectID, c.ClientID)
			if err != nil {
				return err
			}
			if n.RowsAffected() != 1 {
				return configs.Conflict()
			}
			result.ID = c.ClientID
			return s.audit(ctx, tx, a, "revoke", c.ClientID)
		}
		label := strings.TrimSpace(c.Label)
		if c.Action != "issue" || label == "" || len(label) > 100 {
			return configs.Invalid()
		}
		for _, t := range idx.Targets {
			if t.ID != c.ServiceID || t.Environment != c.Environment {
				continue
			}
			target, _ := configs.Resolve(t, idx.Entries)
			token, err := crypto.RandomToken(32)
			if err != nil {
				return err
			}
			result.Token = "sm_cfg_" + token
			result.ID = id.NewConfigClient()
			var expires time.Time
			err = tx.QueryRow(ctx, `INSERT INTO configs.clients(workspace_id,id,project_id,environment,service_id,service,label,token_hash,expires_at)
   VALUES($1,$2,$3,$4,$5,$6,$7,$8,now()+make_interval(days=>$9)) RETURNING expires_at`, a.Workspace, result.ID, c.ProjectID, t.Environment, t.ID, t.Service, label, crypto.HashToken(result.Token), target.TokenDays).Scan(&expires)
			if err != nil {
				return err
			}
			result.ExpiresAt = stamp(&expires)
			return s.audit(ctx, tx, a, "issue", result.ID)
		}
		return configs.Invalid()
	})
	return result, err
}

// Runtime authenticates on every poll, including cache hits and receipts.
func (s *Store) Runtime(ctx context.Context, ws id.WorkspaceID, token, action, version string) (configs.Bundle, error) {
	var out configs.Bundle
	invalid := apperr.Unauthenticated("CONFIG_TOKEN", "Invalid or expired application token.")
	if !strings.HasPrefix(token, "sm_cfg_") || len(token) != 50 {
		return out, invalid
	}
	if (action != "pull" && action != "written" && action != "applied" && action != "failed") || len(version) > 64 {
		return out, configs.Invalid()
	}
	err := pgdb.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var t configs.Target
		var reader string
		// Serialize receipts with revocation and hold the service identity stable.
		err := tx.QueryRow(ctx, `SELECT c.id,s.id,s.project_id,s.environment,s.service FROM configs.clients c JOIN projects.environment_services s
   ON (s.workspace_id,s.project_id,s.id,s.environment,s.service)=(c.workspace_id,c.project_id,c.service_id,c.environment,c.service)
   WHERE c.workspace_id=$1 AND c.token_hash=$2 AND c.expires_at>now() FOR SHARE OF s FOR UPDATE OF c`, ws, crypto.HashToken(token)).Scan(&reader, &t.ID, &t.ProjectID, &t.Environment, &t.Service)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid
		}
		if err != nil {
			return err
		}
		rows, err := entries(ctx, tx, ws.String(), t.ProjectID, false)
		if err != nil {
			return err
		}
		resolved, files := configs.Resolve(t, rows)
		out = configs.Bundle{Version: resolved.Version, PollSeconds: resolved.PollSeconds, Unchanged: version == resolved.Version, Files: []configs.File{}}
		if action == "pull" {
			if !out.Unchanged {
				out.Files = files
			}
			_, err = tx.Exec(ctx, `UPDATE configs.clients SET last_seen=now() WHERE workspace_id=$1 AND id=$2`, ws, reader)
			return err
		}
		if !out.Unchanged {
			return configs.Conflict()
		}
		_, err = tx.Exec(ctx, `UPDATE configs.clients SET reported=$3,result=$4,reported_at=now(),
   applied=CASE WHEN $4='applied' THEN $3 ELSE applied END,applied_at=CASE WHEN $4='applied' THEN now() ELSE applied_at END
   WHERE workspace_id=$1 AND id=$2`, ws, reader, version, action)
		return err
	})
	return out, err
}
