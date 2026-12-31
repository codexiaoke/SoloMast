package pgstore

import (
	"context"
	"errors"
	"sync"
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

// RelayWorker binds a reviewed deployment to the process running outside database transactions.
type RelayWorker struct {
	Slot, Binding string
	Apply         func(bool) string
}

// Supervise holds all node and slot locks on one dedicated session, regardless of network count.
func (s *Store) Supervise(ctx context.Context, ws id.WorkspaceID, node string, workers []RelayWorker, refresh func(*RelaySession) error) error {
	conn, err := s.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	// Never return session locks to the pool after shutdown or a partial acquisition.
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = conn.Conn().Close(cleanup)
	}()
	slots := make([]string, 0, len(workers)+1)
	for _, w := range workers {
		slots = append(slots, w.Slot)
	}
	keys := slots
	if node != "" {
		keys = append(keys, "node/"+node)
	}
	for _, key := range keys {
		var locked bool
		if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1,0))", "mesh/"+ws.String()+"/"+key).Scan(&locked); err != nil {
			return err
		}
		if !locked {
			return errors.New("relay already supervised")
		}
	}
	session := &RelaySession{conn: conn, ws: ws, node: node}
	defer func() {
		for _, w := range workers {
			w.Apply(false)
		}
		if refresh != nil {
			_ = refresh(session)
		}
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	type intent struct {
		network, slot, binding, state string
		version, observed             int
		enabled                       bool
	}
	for {
		if refresh != nil {
			if err := refresh(session); err != nil {
				return err
			}
		}
		// Packet reservations share this session. Release it before callbacks take the meter lock.
		session.mu.Lock()
		read, cancel := context.WithTimeout(ctx, 3*time.Second)
		rows, err := conn.Query(read, `SELECT network_id,slot,binding,version,enabled,observed_version
   FROM mesh.relays WHERE workspace_id=$1 AND slot=ANY($2::text[])`, ws, slots)
		if err != nil {
			cancel()
			session.mu.Unlock()
			return err
		}
		list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*intent, error) {
			v := new(intent)
			err := row.Scan(&v.network, &v.slot, &v.binding, &v.version, &v.enabled, &v.observed)
			return v, err
		})
		session.mu.Unlock()
		cancel()
		if err != nil {
			return err
		}
		desired := make(map[string]*intent, len(list))
		for _, v := range list {
			desired[v.slot] = v
		}
		// A slow startup on one network must not delay stopping another network.
		var wg sync.WaitGroup
		for _, w := range workers {
			v := desired[w.Slot]
			wg.Go(func() {
				if v == nil {
					w.Apply(false)
					return
				}
				match := v.binding == w.Binding
				v.state = w.Apply(v.enabled && match)
				if v.enabled && !match {
					v.state = "mismatch"
				}
			})
		}
		wg.Wait()
		for _, v := range list {
			if !v.enabled && v.observed == v.version {
				continue
			}
			session.mu.Lock()
			write, cancel := context.WithTimeout(ctx, 3*time.Second)
			_, err = conn.Exec(write, `UPDATE mesh.relays SET observed_version=$4,observed_state=$5,sampled_at=clock_timestamp()
    WHERE workspace_id=$1 AND network_id=$2 AND slot=$3 AND version=$4`, ws, v.network, v.slot, v.version, v.state)
			session.mu.Unlock()
			cancel()
			if err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// AuthorizeInstall records dispatch permission, never a premature service receipt.
func (s *Store) AuthorizeInstall(ctx context.Context, a mesh.Actor, n mesh.Network, r mesh.Relay, version int) error {
	return s.write(ctx, a, "requestRelayInstall", r.DeviceID+"/"+r.Node, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT n.id FROM mesh.networks n
   LEFT JOIN mesh.relays r ON r.workspace_id=$1 AND r.network_id=n.id AND r.slot=$3
   WHERE n.workspace_id=$1 AND n.id=$2 AND n.issuer_binding=$4 AND coalesce(r.version,0)=$5
   FOR SHARE OF n`, a.Workspace, n.ID, r.ID, n.Binding, version).Scan(&n.ID)
	})
}
