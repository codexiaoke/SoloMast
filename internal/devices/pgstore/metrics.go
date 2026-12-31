package pgstore

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"solomast/internal/devices"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/deviceproto"
)

// Observe ties the current measurement to an accepted heartbeat. Replayed history cannot backfill panel time.
func (s *Store) Observe(ctx context.Context, k devices.Key, sample deviceproto.Snapshot) error {
	v := devices.Measurement(sample)
	var accepted bool
	err := s.pool.QueryRow(ctx, `WITH accepted AS (
		UPDATE devices.hosts SET last_seen=statement_timestamp(),snapshot=$3
		WHERE workspace_id=$1 AND id=$2 AND revoked_at IS NULL RETURNING last_seen
	), recorded AS (
		INSERT INTO devices.metrics (workspace_id,device_id,sampled_at,day_slot,cpu,memory,disk,swap,rx,tx,read_rate,write_rate,load1,load5,load15)
		SELECT $1,$2,last_seen,mod(floor(extract(epoch FROM last_seen)/86400),8),$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14
		FROM accepted WHERE ($5::real IS NOT NULL OR $6::real IS NOT NULL)
		AND NOT EXISTS (SELECT FROM devices.metrics WHERE workspace_id=$1 AND device_id=$2 AND sampled_at>last_seen - interval '3 seconds')
		ON CONFLICT DO NOTHING
	) SELECT EXISTS (SELECT FROM accepted)`, k.Workspace, k.ID, sample, v.CPU, v.Memory, v.Disk, v.Swap, v.Rx, v.Tx, v.Read, v.Write, v.Load1, v.Load5, v.Load15).Scan(&accepted)
	if err != nil {
		return err
	}
	if !accepted {
		return errors.New("device revoked")
	}
	return nil
}

// Metrics restricts both authorization and observations to the same active pairing.
func (s *Store) Metrics(ctx context.Context, k devices.Key, span time.Duration, step int) (devices.History, error) {
	var h devices.History
	err := s.pool.QueryRow(ctx, `SELECT statement_timestamp() FROM devices.hosts WHERE workspace_id=$1 AND id=$2 AND revoked_at IS NULL`, k.Workspace, k.ID).Scan(&h.End)
	if errors.Is(err, pgx.ErrNoRows) {
		return h, apperr.NotFound("DEVICE_NOT_FOUND", "Device unavailable.")
	}
	if err != nil {
		return h, err
	}
	h.Start, h.Step = h.End.Add(-span), step
	// Breaks must be detected before aggregation, including outages within a single time bucket.
	rows, err := s.pool.Query(ctx, `WITH readings AS (
		SELECT m.*, sampled_at - lag(sampled_at) OVER (ORDER BY sampled_at) AS elapsed
		FROM devices.metrics m
		WHERE workspace_id=$1 AND device_id=$2 AND sampled_at>=$3 AND sampled_at<=$4
		AND EXISTS (SELECT FROM devices.hosts WHERE workspace_id=$1 AND id=$2 AND revoked_at IS NULL)
	)
	SELECT max(sampled_at),count(*),coalesce(bool_or(elapsed > interval '15 seconds'),false),
		avg(cpu),avg(memory),avg(disk),avg(swap),avg(rx),avg(tx),avg(read_rate),avg(write_rate),avg(load1),avg(load5),avg(load15),
		min(cpu),min(memory),min(disk),min(swap),min(rx),min(tx),min(read_rate),min(write_rate),min(load1),min(load5),min(load15),
		max(cpu),max(memory),max(disk),max(swap),max(rx),max(tx),max(read_rate),max(write_rate),max(load1),max(load5),max(load15)
	FROM readings GROUP BY CASE WHEN $5::int=5 THEN sampled_at ELSE date_bin(make_interval(secs=>$5::int),sampled_at,'epoch') END
	ORDER BY max(sampled_at)`, k.Workspace, k.ID, h.Start, h.End, step)
	if err != nil {
		return h, err
	}
	h.Points, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (devices.Point, error) {
		var p devices.Point
		fields := []any{&p.At, &p.Samples, &p.Gap}
		for _, v := range []*devices.Reading{&p.Average, &p.Minimum, &p.Maximum} {
			fields = append(fields, &v.CPU, &v.Memory, &v.Disk, &v.Swap, &v.Rx, &v.Tx, &v.Read, &v.Write, &v.Load1, &v.Load5, &v.Load15)
		}
		err := r.Scan(fields...)
		return p, err
	})
	return h, err
}

// ExpireMetrics keeps offline devices within the same retention limit as active devices.
func (s *Store) ExpireMetrics(ctx context.Context) error {
	for after := ""; ; {
		rows, err := s.pool.Query(ctx, `SELECT DISTINCT workspace_id FROM devices.hosts WHERE workspace_id > $1 ORDER BY workspace_id LIMIT 100`, after)
		if err != nil {
			return err
		}
		workspaces, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil || len(workspaces) == 0 {
			return err
		}
		for _, ws := range workspaces {
			// A bounded delete keeps catch-up after a long shutdown out of a single transaction.
			for {
				tag, err := s.pool.Exec(ctx, `WITH expired AS (
					SELECT device_id,sampled_at,day_slot FROM devices.metrics WHERE workspace_id=$1 AND sampled_at<now()-interval '168 hours' LIMIT 2000
				) DELETE FROM devices.metrics m USING expired e WHERE m.workspace_id=$1
					AND (m.device_id,m.sampled_at,m.day_slot)=(e.device_id,e.sampled_at,e.day_slot)`, ws)
				if err != nil {
					return err
				}
				if tag.RowsAffected() < 2000 {
					break
				}
			}
			after = ws
		}
	}
}
