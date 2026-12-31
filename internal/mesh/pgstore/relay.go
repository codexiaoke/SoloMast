package pgstore

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"solomast/internal/mesh"
	"solomast/internal/platform/id"
)

// Relays never treat a stale acknowledgement as proof of a live listener.
func (s *Store) Relays(ctx context.Context, ws id.WorkspaceID, network string) ([]mesh.RelayStatus, error) {
	rows, err := s.Pool.Query(ctx, `SELECT network_id,slot,binding,enabled,version,sampled_at,
 CASE WHEN version<>observed_version THEN
       CASE WHEN updated_at < now()-interval '12 seconds' THEN 'offline' ELSE 'pending' END
      WHEN enabled AND sampled_at < now()-interval '12 seconds' THEN 'offline'
      ELSE observed_state END
 FROM mesh.relays WHERE workspace_id=$1 AND ($2='' OR network_id=$2) ORDER BY network_id,slot`, ws, network)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (mesh.RelayStatus, error) {
		var r mesh.RelayStatus
		err := row.Scan(&r.NetworkID, &r.ID, &r.Binding, &r.Enabled, &r.Version, &r.SampledAt, &r.State)
		return r, err
	})
}

// SetRelay serializes changes with network removal and rejects stale confirmation dialogs.
func (s *Store) SetRelay(ctx context.Context, a mesh.Actor, n mesh.Network, r mesh.RelayStatus) error {
	action := "disableRelay"
	if r.Enabled {
		action = "enableRelay"
	}
	return s.write(ctx, a, action, n.ID+"/"+r.ID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `UPDATE mesh.networks SET issuer_binding=$3
   WHERE workspace_id=$1 AND id=$2 AND issuer_binding IN ('',$3) RETURNING id`, a.Workspace, n.ID, n.Binding).Scan(&n.ID); err != nil {
			return err
		}
		if r.Version == 0 {
			if !r.Enabled {
				return mesh.Conflict()
			}
			_, err := tx.Exec(ctx, `INSERT INTO mesh.relays(workspace_id,network_id,slot,binding,enabled,version)
    VALUES ($1,$2,$3,$4,true,1)`, a.Workspace, n.ID, r.ID, r.Binding)
			return err
		}
		return tx.QueryRow(ctx, `UPDATE mesh.relays SET enabled=$4,version=version+1,binding=$5,updated_at=now()
   WHERE workspace_id=$1 AND network_id=$2 AND slot=$3 AND version=$6 AND enabled<>$4
   AND ((NOT $4 AND binding=$5) OR ($4 AND observed_version=version AND observed_state='stopped'))
   RETURNING version`, a.Workspace, n.ID, r.ID, r.Enabled, r.Binding, r.Version).Scan(&r.Version)
	})
}

// Supervise owns a single session lock. Process operations never run inside a transaction.
func (s *Store) Supervise(ctx context.Context, i mesh.Issuer, r mesh.Relay, apply func(bool) string) error {
	conn, err := s.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	// Never return the advisory lock to a pooled connection, even after cancellation.
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = conn.Conn().Close(cleanup)
	}()
	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1,0))", "mesh/"+i.Workspace.String()+"/"+r.ID).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return errors.New("relay already supervised")
	}
	defer apply(false)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		var network, binding string
		var version, observed int
		var enabled bool
		read, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := conn.QueryRow(read, `SELECT network_id,binding,version,enabled,observed_version
   FROM mesh.relays WHERE workspace_id=$1 AND slot=$2`, i.Workspace, r.ID).Scan(&network, &binding, &version, &enabled, &observed)
		cancel()
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			apply(false)
		case err != nil:
			return err
		default:
			match := binding == r.Binding(i)
			state := apply(enabled && match)
			if enabled && !match {
				state = "mismatch"
			}
			if enabled || observed != version {
				write, cancel := context.WithTimeout(ctx, 3*time.Second)
				_, err = conn.Exec(write, `UPDATE mesh.relays SET observed_version=$4, observed_state=$5,sampled_at=clock_timestamp()
     WHERE workspace_id=$1 AND network_id=$2 AND slot=$3 AND version=$4`, i.Workspace, network, r.ID, version, state)
				cancel()
				if err != nil {
					return err
				}
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}
