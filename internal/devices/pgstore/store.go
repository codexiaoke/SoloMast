// Package pgstore owns the device registry and its bounded heartbeat records.
package pgstore

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/devices"
	"solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
)

// Store never holds a database connection during host operations.
type Store struct{ pool *pgxpool.Pool }

// New shares the panel connection pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool} }

// Invite stores a digest only and expires stale invitations in this space.
func (s *Store) Invite(ctx context.Context, ws, digest string, end time.Time) error {
	_, err := s.pool.Exec(ctx, `WITH cleanup AS (DELETE FROM devices.invites WHERE workspace_id=$1 AND expires_at<=now())
 INSERT INTO devices.invites(workspace_id,digest,expires_at) VALUES($1,$2,$3)`, ws, digest, end)
	return err
}

// Pair atomically consumes one invitation and registers its device.
func (s *Store) Pair(ctx context.Context, k devices.Key, pub []byte, digest string, local bool) error {
	tag, err := s.pool.Exec(ctx, `WITH used AS (DELETE FROM devices.invites WHERE workspace_id=$1 AND digest=$4 AND expires_at>now() AND NOT $5 RETURNING 1)
 INSERT INTO devices.hosts(workspace_id,id,public_key,local_host,local_digest)
 SELECT $1,$2,$3,$5,CASE WHEN $5 THEN $4::text END WHERE $5 OR EXISTS(SELECT FROM used)`, k.Workspace, k.ID, pub, digest, local)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("expired invitation")
	}
	return nil
}

// Bound rechecks the public key so a revoked client cannot reconnect.
func (s *Store) Bound(ctx context.Context, k devices.Key, pub []byte) bool {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM devices.hosts WHERE workspace_id=$1 AND id=$2 AND public_key=$3 AND revoked_at IS NULL)`, k.Workspace, k.ID, pub).Scan(&ok)
	return err == nil && ok
}

// List keeps the last accepted sample visible when a host disconnects.
func (s *Store) List(ctx context.Context, ws string) ([]devices.Host, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,local_host,last_seen,snapshot FROM devices.hosts WHERE workspace_id=$1 AND revoked_at IS NULL ORDER BY local_host DESC,id`, ws)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (devices.Host, error) {
		var host devices.Host
		err := row.Scan(&host.ID, &host.Local, &host.Seen, &host.Snapshot)
		return host, err
	})
}

// Observe refuses stale heartbeats after revocation.
func (s *Store) Observe(ctx context.Context, k devices.Key, sample deviceproto.Snapshot) error {
	tag, err := s.pool.Exec(ctx, `UPDATE devices.hosts SET last_seen=now(),snapshot=$3 WHERE workspace_id=$1 AND id=$2 AND revoked_at IS NULL`, k.Workspace, k.ID, sample)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("device revoked")
	}
	return nil
}

// Revoke invalidates the binding before its socket is closed.
func (s *Store) Revoke(ctx context.Context, k devices.Key) error {
	tag, err := s.pool.Exec(ctx, `UPDATE devices.hosts SET revoked_at=now() WHERE workspace_id=$1 AND id=$2 AND revoked_at IS NULL`, k.Workspace, k.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("device unavailable")
	}
	return nil
}

// Audit keeps terminal bytes and file contents out of the action ledger.
func (s *Store) Audit(ctx context.Context, k devices.Key, actor, action, result string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO devices.actions(workspace_id,id,device_id,actor_id,action,result) VALUES ($1,$2,$3,$4,$5,$6)`, k.Workspace, id.NewAudit().String(), k.ID, actor, action, result)
	return err
}
