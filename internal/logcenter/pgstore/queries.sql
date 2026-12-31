-- name: GetProjectBrief :one
SELECT id, name, slug
FROM projects.projects
WHERE workspace_id = $1 AND id = $2;

-- name: ListSources :many
SELECT
  s.id, s.workspace_id, s.project_id, p.name AS project_name, p.slug AS project_slug,
  s.enabled, s.ingest_key_prefix, s.daily_limit, s.retention_days,
  CASE WHEN s.counter_day = CURRENT_DATE THEN s.events_today ELSE 0 END::integer AS events_today,
  CASE WHEN s.counter_day = CURRENT_DATE THEN s.dropped_today ELSE 0 END::integer AS dropped_today,
  s.created_at, s.updated_at
FROM logcenter.sources s
JOIN projects.projects p ON p.id = s.project_id
WHERE s.workspace_id = $1
ORDER BY s.updated_at DESC;

-- name: GetSourceByProject :one
SELECT
  s.id, s.workspace_id, s.project_id, p.name AS project_name, p.slug AS project_slug,
  s.enabled, s.ingest_key_prefix, s.daily_limit, s.retention_days,
  CASE WHEN s.counter_day = CURRENT_DATE THEN s.events_today ELSE 0 END::integer AS events_today,
  CASE WHEN s.counter_day = CURRENT_DATE THEN s.dropped_today ELSE 0 END::integer AS dropped_today,
  s.created_at, s.updated_at
FROM logcenter.sources s
JOIN projects.projects p ON p.id = s.project_id
WHERE s.workspace_id = $1 AND s.project_id = $2;

-- name: GetSourceByKeyHash :one
SELECT
  s.id, s.workspace_id, s.project_id, p.name AS project_name, p.slug AS project_slug,
  s.enabled, s.ingest_key_prefix, s.daily_limit, s.retention_days,
  CASE WHEN s.counter_day = CURRENT_DATE THEN s.events_today ELSE 0 END::integer AS events_today,
  CASE WHEN s.counter_day = CURRENT_DATE THEN s.dropped_today ELSE 0 END::integer AS dropped_today,
  s.created_at, s.updated_at
FROM logcenter.sources s
JOIN projects.projects p ON p.id = s.project_id
WHERE s.ingest_key_hash = $1;

-- name: UpsertSource :one
INSERT INTO logcenter.sources (
  id, workspace_id, project_id, enabled, ingest_key_hash, ingest_key_prefix,
  daily_limit, retention_days
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8
)
ON CONFLICT (workspace_id, project_id) DO UPDATE SET
  updated_at = NOW()
RETURNING id, workspace_id, project_id, enabled, ingest_key_prefix, daily_limit, retention_days, events_today, dropped_today, created_at, updated_at;

-- name: UpdateSourceConfig :one
UPDATE logcenter.sources
SET
  enabled = COALESCE(sqlc.narg(enabled), enabled),
  daily_limit = COALESCE(sqlc.narg(daily_limit), daily_limit),
  retention_days = COALESCE(sqlc.narg(retention_days), retention_days),
  updated_at = NOW()
WHERE workspace_id = $1 AND project_id = $2
RETURNING id, workspace_id, project_id, enabled, ingest_key_prefix, daily_limit, retention_days,
  CASE WHEN counter_day = CURRENT_DATE THEN events_today ELSE 0 END::integer AS events_today,
  CASE WHEN counter_day = CURRENT_DATE THEN dropped_today ELSE 0 END::integer AS dropped_today,
  created_at, updated_at;

-- name: RotateSourceKey :one
UPDATE logcenter.sources
SET
  ingest_key_hash = $3,
  ingest_key_prefix = $4,
  updated_at = NOW()
WHERE workspace_id = $1 AND project_id = $2
RETURNING id, workspace_id, project_id, enabled, ingest_key_prefix, daily_limit, retention_days,
  CASE WHEN counter_day = CURRENT_DATE THEN events_today ELSE 0 END::integer AS events_today,
  CASE WHEN counter_day = CURRENT_DATE THEN dropped_today ELSE 0 END::integer AS dropped_today,
  created_at, updated_at;

-- name: AddSourceCounters :exec
UPDATE logcenter.sources
SET
  events_today = CASE WHEN counter_day = CURRENT_DATE THEN events_today + $2 ELSE $2 END,
  dropped_today = CASE WHEN counter_day = CURRENT_DATE THEN dropped_today + $3 ELSE $3 END,
  counter_day = CURRENT_DATE,
  updated_at = NOW()
WHERE id = $1;

-- name: InsertEntry :exec
INSERT INTO logcenter.entries (
  id, workspace_id, project_id, source_id, environment, service, level,
  message, trace_id, release_version, attrs, redacted, occurred_at
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
);

-- name: QueryLogEntries :many
SELECT
  e.id, e.workspace_id, e.project_id, p.name AS project_name,
  e.environment, e.service, e.level, e.message, e.trace_id,
  e.release_version, e.attrs, e.redacted, e.occurred_at, e.received_at
FROM logcenter.entries e
JOIN projects.projects p ON p.id = e.project_id
WHERE e.workspace_id = $1
  AND (sqlc.narg(project_id)::text IS NULL OR e.project_id = sqlc.narg(project_id))
  AND (sqlc.narg(level)::text IS NULL OR e.level = sqlc.narg(level))
  AND (sqlc.narg(environment)::text IS NULL OR e.environment = sqlc.narg(environment))
  AND (sqlc.narg(service)::text IS NULL OR e.service = sqlc.narg(service))
  AND (sqlc.narg(trace_id)::text IS NULL OR e.trace_id = sqlc.narg(trace_id))
  AND (
    sqlc.narg(query)::text IS NULL
    OR e.message ILIKE '%' || sqlc.narg(query) || '%'
    OR e.service ILIKE '%' || sqlc.narg(query) || '%'
    OR e.trace_id ILIKE '%' || sqlc.narg(query) || '%'
  )
ORDER BY e.occurred_at DESC, e.id DESC
LIMIT $2 OFFSET $3;

-- name: CountLogEntries :one
SELECT
  COUNT(*)::bigint AS total,
  COUNT(*) FILTER (WHERE e.level = 'debug')::bigint AS debug_count,
  COUNT(*) FILTER (WHERE e.level = 'info')::bigint AS info_count,
  COUNT(*) FILTER (WHERE e.level = 'warn')::bigint AS warn_count,
  COUNT(*) FILTER (WHERE e.level = 'error')::bigint AS error_count,
  COUNT(*) FILTER (WHERE e.level = 'fatal')::bigint AS fatal_count
FROM logcenter.entries e
WHERE e.workspace_id = $1
  AND (sqlc.narg(project_id)::text IS NULL OR e.project_id = sqlc.narg(project_id))
  AND (sqlc.narg(level)::text IS NULL OR e.level = sqlc.narg(level))
  AND (sqlc.narg(environment)::text IS NULL OR e.environment = sqlc.narg(environment))
  AND (sqlc.narg(service)::text IS NULL OR e.service = sqlc.narg(service))
  AND (sqlc.narg(trace_id)::text IS NULL OR e.trace_id = sqlc.narg(trace_id))
  AND (
    sqlc.narg(query)::text IS NULL
    OR e.message ILIKE '%' || sqlc.narg(query) || '%'
    OR e.service ILIKE '%' || sqlc.narg(query) || '%'
    OR e.trace_id ILIKE '%' || sqlc.narg(query) || '%'
  );
