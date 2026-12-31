package pgstore

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/mesh"
	"solomast/internal/platform/id"
)

// SetRelayPolicy compares the shared node revision even when edited from a different network.
func (s *Store) SetRelayPolicy(ctx context.Context, a mesh.Actor, node string, version int, p mesh.RelayPolicy) error {
	return s.write(ctx, a, "setRelayLimits", node, func(tx pgx.Tx) error {
		if version == 0 {
			_, err := tx.Exec(ctx, `INSERT INTO mesh.relay_limits(workspace_id,node,mbps,quota_mib,period) VALUES($1,$2,$3,$4,$5)`, a.Workspace, node, p.Mbps, p.QuotaMiB, p.Period)
			return err
		}
		return tx.QueryRow(ctx, `UPDATE mesh.relay_limits SET mbps=$3,quota_mib=$4,period=$5,version=version+1
   WHERE workspace_id=$1 AND node=$2 AND version=$6 RETURNING version`, a.Workspace, node, p.Mbps, p.QuotaMiB, p.Period, version).Scan(&version)
	})
}

// RelayBudgets aggregates UTC days so changing the window cannot manufacture a fresh allowance.
func (s *Store) RelayBudgets(ctx context.Context, ws id.WorkspaceID) (map[string]mesh.RelayBudget, error) {
	rows, err := s.Pool.Query(ctx, `WITH scope AS (
 SELECT *,greatest(accounted_day,date_trunc('day',now(),'UTC')) AS today
 FROM mesh.relay_limits WHERE workspace_id=$1)
 SELECT l.node,l.version,l.mbps,l.quota_mib,l.period,l.sampled_at,
 l.version=l.observed_version AND coalesce(l.sampled_at>now()-interval '12 seconds',false) AND l.today=l.accounted_day,
 l.exhausted AND l.today=l.accounted_day AND l.version=l.observed_version,
 l.today,coalesce(d.used_bytes,0),coalesce(d.held_bytes,0),coalesce(d.by_slot,'{}')
 FROM scope l LEFT JOIN mesh.relay_days d ON d.workspace_id=$1 AND d.node=l.node
 AND d.day BETWEEN date_trunc(l.period,l.today,'UTC') AND l.today`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]mesh.RelayBudget{}
	for rows.Next() {
		var node string
		var b mesh.RelayBudget
		var today time.Time
		var slots map[string]int64
		if err := rows.Scan(&node, &b.Version, &b.Mbps, &b.QuotaMiB, &b.Period, &b.SampledAt, &b.Applied, &b.Exhausted, &today, &b.Used, &b.Held, &slots); err != nil {
			return nil, err
		}
		prior := out[node]
		b.Used += prior.Used
		b.Held += prior.Held
		for k, v := range prior.BySlot {
			slots[k] += v
		}
		b.BySlot = slots
		reset := periodEnd(today, b.Period)
		b.ResetAt = &reset
		out[node] = b
	}
	return out, rows.Err()
}

func periodEnd(day time.Time, period string) time.Time {
	day = day.UTC()
	if period == "month" {
		return time.Date(day.Year(), day.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	}
	return day.AddDate(0, 0, 1)
}

// RelaySession keeps reservations on the same database connection that owns the node lock.
type RelaySession struct {
	mu   sync.Mutex
	conn *pgxpool.Conn
	ws   id.WorkspaceID
	node string
}

// Reservation tracks only this process's block. Crashes leave earlier blocks frozen.
type Reservation struct {
	Day, Deadline time.Time
	Held          int64
	Used          map[string]int64
	Mbps          int
	Exhausted     bool
}

// Exchange closes the preceding block and durably reserves credit before another packet can pass.
func (s *RelaySession) Exchange(previous Reservation, request int64) (Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	next := Reservation{Used: map[string]int64{}}
	err := pgx.BeginFunc(ctx, s.conn, func(tx pgx.Tx) error {
		var now, priorDay time.Time
		var period string
		var limit int64
		var blocked bool
		err := tx.QueryRow(ctx, `SELECT mbps,quota_mib::bigint*1048576,period,clock_timestamp(),accounted_day,
    exhausted AND version=observed_version FROM mesh.relay_limits
    WHERE workspace_id=$1 AND node=$2 FOR UPDATE`, s.ws, s.node).Scan(&next.Mbps, &limit, &period, &now, &priorDay, &blocked)
		if errors.Is(err, pgx.ErrNoRows) && previous.Held == 0 {
			return nil
		}
		if err != nil {
			return err
		}
		next.Day = now.UTC().Truncate(24 * time.Hour)
		if next.Day.Before(priorDay) {
			return errors.New("relay accounting clock moved backwards")
		}
		// Measure from before the round trip so a slow query cannot extend yesterday's reservation.
		next.Deadline = start.Add(next.Day.Add(24 * time.Hour).Sub(now))
		if previous.Held > 0 {
			if err := s.settle(ctx, tx, previous); err != nil {
				return err
			}
		}
		next.Exhausted = blocked && next.Day.Before(periodEnd(priorDay, period))
		if limit > 0 {
			var total int64
			err = tx.QueryRow(ctx, `SELECT coalesce(sum(used_bytes+held_bytes),0)::bigint FROM mesh.relay_days
    WHERE workspace_id=$1 AND node=$2 AND day>=date_trunc($3::text,$4::timestamptz,'UTC')`, s.ws, s.node, period, next.Day).Scan(&total)
			if err != nil {
				return err
			}
			limit -= total
			next.Exhausted = next.Exhausted || limit <= 0 || request > limit
		}
		if request > 0 && !next.Exhausted {
			next.Held = max(64<<10, request)
			if limit > 0 {
				next.Held = min(limit, next.Held)
			}
			_, err = tx.Exec(ctx, `INSERT INTO mesh.relay_days(workspace_id,node,day,held_bytes) VALUES($1,$2,$3,$4)
    ON CONFLICT(workspace_id,node,day) DO UPDATE SET held_bytes=mesh.relay_days.held_bytes+excluded.held_bytes`, s.ws, s.node, next.Day, next.Held)
			if err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE mesh.relay_limits SET observed_version=version,sampled_at=clock_timestamp(),
    accounted_day=$3,exhausted=$4 WHERE workspace_id=$1 AND node=$2`, s.ws, s.node, next.Day, next.Exhausted)
		return err
	})
	return next, err
}

func (s *RelaySession) settle(ctx context.Context, tx pgx.Tx, r Reservation) error {
	var slots map[string]int64
	err := tx.QueryRow(ctx, `SELECT by_slot FROM mesh.relay_days WHERE workspace_id=$1 AND node=$2 AND day=$3 FOR UPDATE`, s.ws, s.node, r.Day).Scan(&slots)
	if err != nil {
		return err
	}
	var total int64
	for slot, used := range r.Used {
		slots[slot] += used
		total += used
	}
	if total > r.Held {
		return errors.New("invalid relay reservation")
	}
	_, err = tx.Exec(ctx, `UPDATE mesh.relay_days SET held_bytes=held_bytes-$4,used_bytes=used_bytes+$5,by_slot=$6
  WHERE workspace_id=$1 AND node=$2 AND day=$3`, s.ws, s.node, r.Day, r.Held, total, slots)
	return err
}
