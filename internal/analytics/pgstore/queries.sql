-- name: ListWorkspaceProjects :many
SELECT id, name, slug
FROM projects.projects
WHERE workspace_id = $1
ORDER BY updated_at DESC, id ASC;

-- name: GetProjectBrief :one
SELECT id, name, slug
FROM projects.projects
WHERE workspace_id = $1 AND id = $2;

-- name: ListSources :many
SELECT
  s.id, s.workspace_id, s.project_id, p.name AS project_name, p.slug AS project_slug,
  s.enabled, s.ingest_key_prefix, s.daily_limit, s.retention_days, s.allowed_origins,
  CASE WHEN s.counter_day = CURRENT_DATE THEN s.events_today ELSE 0 END::integer AS events_today,
  CASE WHEN s.counter_day = CURRENT_DATE THEN s.dropped_today ELSE 0 END::integer AS dropped_today,
  s.created_at, s.updated_at
FROM analytics.sources s
JOIN projects.projects p ON p.id = s.project_id
WHERE s.workspace_id = $1
ORDER BY s.updated_at DESC;

-- name: GetSourceByProject :one
SELECT
  s.id, s.workspace_id, s.project_id, p.name AS project_name, p.slug AS project_slug,
  s.enabled, s.ingest_key_prefix, s.daily_limit, s.retention_days, s.allowed_origins,
  CASE WHEN s.counter_day = CURRENT_DATE THEN s.events_today ELSE 0 END::integer AS events_today,
  CASE WHEN s.counter_day = CURRENT_DATE THEN s.dropped_today ELSE 0 END::integer AS dropped_today,
  s.created_at, s.updated_at
FROM analytics.sources s
JOIN projects.projects p ON p.id = s.project_id
WHERE s.workspace_id = $1 AND s.project_id = $2;

-- name: GetSourceByKeyHash :one
SELECT
  s.id, s.workspace_id, s.project_id, p.name AS project_name, p.slug AS project_slug,
  s.enabled, s.ingest_key_prefix, s.daily_limit, s.retention_days, s.allowed_origins,
  CASE WHEN s.counter_day = CURRENT_DATE THEN s.events_today ELSE 0 END::integer AS events_today,
  CASE WHEN s.counter_day = CURRENT_DATE THEN s.dropped_today ELSE 0 END::integer AS dropped_today,
  s.created_at, s.updated_at
FROM analytics.sources s
JOIN projects.projects p ON p.id = s.project_id
WHERE s.ingest_key_hash = $1;

-- name: UpsertSource :one
INSERT INTO analytics.sources (
  id, workspace_id, project_id, enabled, ingest_key_hash, ingest_key_prefix,
  daily_limit, retention_days, allowed_origins
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9
)
ON CONFLICT (workspace_id, project_id) DO UPDATE SET
  updated_at = NOW()
RETURNING id, workspace_id, project_id, enabled, ingest_key_prefix, daily_limit, retention_days, allowed_origins, events_today, dropped_today, created_at, updated_at;

-- name: UpdateSourceConfig :one
UPDATE analytics.sources
SET
  enabled = COALESCE(sqlc.narg(enabled), enabled),
  daily_limit = COALESCE(sqlc.narg(daily_limit), daily_limit),
  retention_days = COALESCE(sqlc.narg(retention_days), retention_days),
  allowed_origins = COALESCE(sqlc.narg(allowed_origins), allowed_origins),
  updated_at = NOW()
WHERE workspace_id = $1 AND project_id = $2
RETURNING id, workspace_id, project_id, enabled, ingest_key_prefix, daily_limit, retention_days, allowed_origins,
  CASE WHEN counter_day = CURRENT_DATE THEN events_today ELSE 0 END::integer AS events_today,
  CASE WHEN counter_day = CURRENT_DATE THEN dropped_today ELSE 0 END::integer AS dropped_today,
  created_at, updated_at;

-- name: RotateSourceKey :one
UPDATE analytics.sources
SET
  ingest_key_hash = $3,
  ingest_key_prefix = $4,
  updated_at = NOW()
WHERE workspace_id = $1 AND project_id = $2
RETURNING id, workspace_id, project_id, enabled, ingest_key_prefix, daily_limit, retention_days, allowed_origins,
  CASE WHEN counter_day = CURRENT_DATE THEN events_today ELSE 0 END::integer AS events_today,
  CASE WHEN counter_day = CURRENT_DATE THEN dropped_today ELSE 0 END::integer AS dropped_today,
  created_at, updated_at;

-- name: IncrementSourceEvents :exec
UPDATE analytics.sources
SET
  events_today = CASE WHEN counter_day = CURRENT_DATE THEN events_today + 1 ELSE 1 END,
  dropped_today = CASE WHEN counter_day = CURRENT_DATE THEN dropped_today ELSE 0 END,
  counter_day = CURRENT_DATE,
  updated_at = NOW()
WHERE id = $1;

-- name: IncrementSourceDropped :exec
UPDATE analytics.sources
SET
  events_today = CASE WHEN counter_day = CURRENT_DATE THEN events_today ELSE 0 END,
  dropped_today = CASE WHEN counter_day = CURRENT_DATE THEN dropped_today + 1 ELSE 1 END,
  counter_day = CURRENT_DATE,
  updated_at = NOW()
WHERE id = $1;

-- name: InsertEvent :exec
INSERT INTO analytics.events (
  id, workspace_id, project_id, source_id, event_name, distinct_hash, session_hash,
  release_version, channel, platform, os_version, path, props, occurred_at
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
);

-- name: QueryWorkspaceTotals :one
SELECT
  COUNT(DISTINCT NULLIF(distinct_hash, '')) FILTER (WHERE occurred_at >= $3)::bigint AS total_dau,
  COUNT(DISTINCT NULLIF(distinct_hash, '')) FILTER (WHERE occurred_at >= $4)::bigint AS total_wau,
  COUNT(*) FILTER (WHERE occurred_at >= $2)::bigint AS total_events
FROM analytics.events
WHERE workspace_id = $1 AND occurred_at >= LEAST($2, $4);

-- name: QueryWorkspaceByProject :many
SELECT
  project_id,
  COUNT(DISTINCT NULLIF(distinct_hash, '')) FILTER (WHERE occurred_at >= $3)::bigint AS dau,
  COUNT(DISTINCT NULLIF(distinct_hash, '')) FILTER (WHERE occurred_at >= $4)::bigint AS wau,
  COUNT(*) FILTER (WHERE occurred_at >= $2)::bigint AS events_in_period,
  COALESCE(
    (ARRAY_AGG(release_version ORDER BY occurred_at DESC) FILTER (WHERE release_version <> ''))[1],
    ''
  )::text AS latest_version
FROM analytics.events
WHERE workspace_id = $1 AND occurred_at >= LEAST($2, $4)
GROUP BY project_id;

-- name: QueryProjectTotals :one
SELECT
  COUNT(DISTINCT NULLIF(distinct_hash, '')) FILTER (WHERE occurred_at >= $4)::bigint AS dau,
  COUNT(DISTINCT NULLIF(distinct_hash, '')) FILTER (WHERE occurred_at >= $5)::bigint AS wau,
  COUNT(*) FILTER (WHERE occurred_at >= $3)::bigint AS total_events
FROM analytics.events
WHERE workspace_id = $1 AND project_id = $2 AND occurred_at >= LEAST($3, $5);

-- name: QueryProjectDaily :many
SELECT
  TO_CHAR(occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD')::text AS day,
  COUNT(DISTINCT NULLIF(distinct_hash, ''))::bigint AS active_users,
  COUNT(*)::bigint AS events
FROM analytics.events
WHERE workspace_id = $1 AND project_id = $2 AND occurred_at >= $3
GROUP BY 1
ORDER BY 1 ASC;

-- name: QueryProjectVersions :many
SELECT
  COALESCE(NULLIF(release_version, ''), '未标注版本')::text AS version,
  channel,
  COUNT(DISTINCT NULLIF(distinct_hash, ''))::bigint AS active_users,
  COUNT(*)::bigint AS events,
  MAX(occurred_at)::timestamptz AS last_seen_at
FROM analytics.events
WHERE workspace_id = $1 AND project_id = $2 AND occurred_at >= $3
GROUP BY 1, 2
ORDER BY events DESC, last_seen_at DESC
LIMIT 20;

-- name: QueryProjectPlatforms :many
SELECT
  platform::text AS key,
  COUNT(*)::bigint AS events,
  COUNT(DISTINCT NULLIF(distinct_hash, ''))::bigint AS users
FROM analytics.events
WHERE workspace_id = $1 AND project_id = $2 AND occurred_at >= $3
GROUP BY 1
ORDER BY events DESC
LIMIT 12;

-- name: QueryProjectTopEvents :many
SELECT
  event_name::text AS key,
  COUNT(*)::bigint AS events,
  COUNT(DISTINCT NULLIF(distinct_hash, ''))::bigint AS users
FROM analytics.events
WHERE workspace_id = $1 AND project_id = $2 AND occurred_at >= $3
GROUP BY 1
ORDER BY events DESC
LIMIT 15;

-- name: QueryProjectTopPaths :many
SELECT
  path::text AS key,
  COUNT(*)::bigint AS events,
  COUNT(DISTINCT NULLIF(distinct_hash, ''))::bigint AS users
FROM analytics.events
WHERE workspace_id = $1 AND project_id = $2 AND occurred_at >= $3 AND path <> ''
GROUP BY 1
ORDER BY events DESC
LIMIT 15;
