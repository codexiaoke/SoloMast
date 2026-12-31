// Package pgstore stores workspace-scoped network metadata and installation receipts.
package pgstore

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/access"
	"solomast/internal/mesh"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// Store writes an audit entry in each successful network transaction.
type Store struct {
	Pool  *pgxpool.Pool
	Audit func(context.Context, pgx.Tx, access.AuditEntry) error
}

func (s *Store) write(ctx context.Context, a mesh.Actor, action, target string, change func(pgx.Tx) error) error {
	err := pgdb.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		// Match workspace membership changes' lock order before serializing reservations per network.
		var authorized bool
		err := tx.QueryRow(ctx, `SELECT u.is_active AND u.role='super_admin' AND m.role='owner'
   FROM access.workspaces w JOIN access.workspace_members m ON m.workspace_id=w.id
   JOIN access.users u ON u.id=m.user_id WHERE w.id=$1 AND m.user_id=$2
   FOR SHARE OF w,m,u`, a.Workspace, a.User).Scan(&authorized)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !authorized {
			return mesh.Denied()
		}
		if err != nil {
			return err
		}
		if err = change(tx); err != nil {
			return err
		}
		return s.Audit(ctx, tx, access.AuditEntry{WorkspaceID: a.Workspace, ActorID: a.User, Action: "mesh." + action, TargetType: "mesh", TargetID: target, Result: access.AuditResultSuccess})
	})
	var db *pgconn.PgError
	if errors.Is(err, pgx.ErrNoRows) || errors.As(err, &db) && db.Code == "23505" {
		return mesh.Conflict()
	}
	return err
}

const memberFields = `m.id,m.network_id,m.device_name,m.address::text,m.instance_id,m.state,m.invite_until,m.valid_until,m.updated_at,m.approved_by,m.allow_tun`

func fields(m *mesh.Member) []any {
	return []any{&m.ID, &m.NetworkID, &m.DeviceName, &m.Address, &m.Instance, &m.State, &m.InviteUntil, &m.ValidUntil, &m.Updated, &m.Owner, &m.AllowTun}
}

// List excludes request digests and RPC endpoint metadata.
func (s *Store) List(ctx context.Context, ws id.WorkspaceID) (mesh.Snapshot, error) {
	var out mesh.Snapshot
	rows, err := s.Pool.Query(ctx, `SELECT id,name,cidr::text,issuer_binding FROM mesh.networks WHERE workspace_id=$1 ORDER BY id`, ws)
	if err != nil {
		return out, err
	}
	out.Networks, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (mesh.Network, error) {
		var n mesh.Network
		err := r.Scan(&n.ID, &n.Name, &n.CIDR, &n.Binding)
		return n, err
	})
	if err != nil {
		return out, err
	}
	rows, err = s.Pool.Query(ctx, `SELECT `+memberFields+` FROM mesh.members m WHERE m.workspace_id=$1 ORDER BY m.id DESC`, ws)
	if err != nil {
		return out, err
	}
	out.Members, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (mesh.Member, error) {
		var m mesh.Member
		err := r.Scan(fields(&m)...)
		return m, err
	})
	return out, err
}

// Create reserves the address range only in the current workspace.
func (s *Store) Create(ctx context.Context, a mesh.Actor, n mesh.Network) error {
	return s.write(ctx, a, "create", n.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO mesh.networks(workspace_id,id,name,cidr) VALUES ($1,$2,$3,$4::text::cidr)`, a.Workspace, n.ID, n.Name, n.CIDR)
		return err
	})
}

// Remove refuses to orphan unexpired or unconfirmed credentials.
func (s *Store) Remove(ctx context.Context, a mesh.Actor, network string) error {
	return s.write(ctx, a, "remove", network, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT id FROM mesh.networks WHERE workspace_id=$1 AND id=$2 FOR UPDATE`, a.Workspace, network).Scan(&network); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `DELETE FROM mesh.networks WHERE workspace_id=$1 AND id=$2
    AND NOT EXISTS (SELECT FROM mesh.relays WHERE workspace_id=$1 AND network_id=$2
     AND (enabled OR observed_version<>version OR observed_state<>'stopped'))
    AND NOT EXISTS (SELECT FROM mesh.members WHERE workspace_id=$1 AND network_id=$2
     AND state<>'revoked' AND valid_until>now() AND (state<>'pending' OR invite_until>now())) RETURNING id`, a.Workspace, network).Scan(&network)
	})
}

// Find resolves an owner-selected network.
func (s *Store) Find(ctx context.Context, ws id.WorkspaceID, network string) (mesh.Network, error) {
	var n mesh.Network
	err := s.Pool.QueryRow(ctx, `SELECT id,name,cidr::text,issuer_binding FROM mesh.networks WHERE workspace_id=$1 AND id=$2`, ws, network).Scan(&n.ID, &n.Name, &n.CIDR, &n.Binding)
	if errors.Is(err, pgx.ErrNoRows) {
		return n, mesh.Denied()
	}
	return n, err
}

// Invite reserves the lowest free address and pins the deployment configuration atomically.
func (s *Store) Invite(ctx context.Context, a mesh.Actor, n mesh.Network, m mesh.Member, hash, target string) error {
	return s.write(ctx, a, "invite", m.ID, func(tx pgx.Tx) error {
		// The lock must precede the allocation statement so concurrent inserts are visible to it.
		if err := tx.QueryRow(ctx, `UPDATE mesh.networks SET issuer_binding=$3
   WHERE workspace_id=$1 AND id=$2 AND issuer_binding IN ('',$3) RETURNING id`, a.Workspace, n.ID, n.Binding).Scan(&n.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE mesh.members SET state='revoked',updated_at=now()
    WHERE workspace_id=$1 AND network_id=$2 AND state<>'revoked' AND
    (valid_until<=now() OR (state='pending' AND invite_until<=now()))`, a.Workspace, n.ID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO mesh.members(workspace_id,id,network_id,device_name,approved_by,proof_hash,instance_id,address,state,invite_until,valid_until,allow_tun)
    SELECT $1,$2,$3,$4,$5,$6,$7,n.cidr::inet + k,'pending',$8,$9,$11
    FROM mesh.networks n CROSS JOIN generate_series(2,254) AS k
    WHERE n.workspace_id=$1 AND n.id=$3 AND host(n.cidr::inet+k)<>$10
      AND NOT EXISTS (SELECT FROM mesh.members m WHERE m.workspace_id=$1 AND m.network_id=$3 AND m.state<>'revoked' AND m.address=n.cidr::inet+k)
    ORDER BY k LIMIT 1 RETURNING id`, a.Workspace, m.ID, n.ID, m.DeviceName, a.User, hash, m.Instance, m.InviteUntil, m.ValidUntil, target, m.AllowTun).Scan(&m.ID)
	})
}

// Lookup hides stale or revoked invitations from the bearer-only endpoint.
func (s *Store) Lookup(ctx context.Context, ws id.WorkspaceID, member, proof string) (mesh.Network, mesh.Member, error) {
	var n mesh.Network
	var m mesh.Member
	args := append([]any{&n.ID, &n.Name, &n.CIDR, &n.Binding}, fields(&m)...)
	err := s.Pool.QueryRow(ctx, `SELECT n.id,n.name,n.cidr::text,n.issuer_binding,`+memberFields+`
   FROM mesh.members m JOIN mesh.networks n ON n.workspace_id=m.workspace_id AND n.id=m.network_id
   WHERE m.workspace_id=$1 AND m.id=$2 AND ($3='' OR (m.proof_hash=$3 AND m.invite_until>now()
     AND m.valid_until>now() AND m.state NOT IN ('revoking','revoked')
     AND EXISTS (SELECT FROM access.workspace_members a JOIN access.users u ON u.id=a.user_id
       WHERE a.workspace_id=$1 AND a.user_id=m.approved_by AND a.role='owner' AND u.is_active AND u.role='super_admin')))`, ws, member, proof).Scan(args...)
	if errors.Is(err, pgx.ErrNoRows) {
		return n, m, mesh.Denied()
	}
	return n, m, err
}

// Transition fences stale issuer responses, including a previous attempt in the same state.
func (s *Store) Transition(ctx context.Context, a mesh.Actor, m mesh.Member, next string, end time.Time, claim bool) (mesh.Member, error) {
	err := s.write(ctx, a, next, m.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `UPDATE mesh.members AS m SET state=$5,valid_until=least(valid_until,$6),updated_at=clock_timestamp()
   WHERE workspace_id=$1 AND id=$2 AND state=$3 AND updated_at=$4
    AND (NOT $7 OR (approved_by=$8 AND invite_until>clock_timestamp() AND valid_until>clock_timestamp()))
   RETURNING `+memberFields, a.Workspace, m.ID, m.State, m.Updated, next, end, claim, a.User).Scan(fields(&m)...)
	})
	return m, err
}
