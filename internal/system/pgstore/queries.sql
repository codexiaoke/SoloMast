-- System domain SQL queries covering the unified operation timeline.
-- Every read and write explicitly scopes by workspace_id = $1 to enforce tenant isolation.

-- name: InsertTimelineEvent :one
INSERT INTO timeline_events (
    id,
    workspace_id,
    operation_id,
    event_type,
    actor_id,
    project_id,
    resource_type,
    resource_id,
    summary,
    metadata,
    occurred_at,
    received_at
) VALUES ($2, $1, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING id, workspace_id, operation_id, event_type, actor_id, project_id, resource_type, resource_id, summary, metadata, occurred_at, received_at;

-- name: ListTimelineEvents :many
SELECT id, workspace_id, operation_id, event_type, actor_id, project_id, resource_type, resource_id, summary, metadata, occurred_at, received_at
FROM timeline_events
WHERE workspace_id = $1
  AND (sqlc.narg('project_id')::text IS NULL OR project_id = sqlc.narg('project_id')::text)
  AND (sqlc.narg('operation_id')::text IS NULL OR operation_id = sqlc.narg('operation_id')::text)
  AND (sqlc.narg('event_type')::text IS NULL OR event_type = sqlc.narg('event_type')::text)
  AND (sqlc.narg('occurred_from')::timestamptz IS NULL OR occurred_at >= sqlc.narg('occurred_from')::timestamptz)
  AND (sqlc.narg('occurred_to')::timestamptz IS NULL OR occurred_at <= sqlc.narg('occurred_to')::timestamptz)
ORDER BY occurred_at DESC, id DESC
LIMIT sqlc.arg('limit_rows')::int
OFFSET sqlc.arg('offset_rows')::int;

-- name: CountTimelineEvents :one
SELECT COUNT(*)::bigint
FROM timeline_events
WHERE workspace_id = $1
  AND (sqlc.narg('project_id')::text IS NULL OR project_id = sqlc.narg('project_id')::text)
  AND (sqlc.narg('operation_id')::text IS NULL OR operation_id = sqlc.narg('operation_id')::text)
  AND (sqlc.narg('event_type')::text IS NULL OR event_type = sqlc.narg('event_type')::text)
  AND (sqlc.narg('occurred_from')::timestamptz IS NULL OR occurred_at >= sqlc.narg('occurred_from')::timestamptz)
  AND (sqlc.narg('occurred_to')::timestamptz IS NULL OR occurred_at <= sqlc.narg('occurred_to')::timestamptz);
