-- System domain SQL queries covering the unified operation timeline and background tasks.
-- Every read and write explicitly scopes by workspace_id = $1 to enforce tenant isolation.

-- name: InsertTimelineEvent :one
INSERT INTO system.timeline_events (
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
FROM system.timeline_events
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
FROM system.timeline_events
WHERE workspace_id = $1
  AND (sqlc.narg('project_id')::text IS NULL OR project_id = sqlc.narg('project_id')::text)
  AND (sqlc.narg('operation_id')::text IS NULL OR operation_id = sqlc.narg('operation_id')::text)
  AND (sqlc.narg('event_type')::text IS NULL OR event_type = sqlc.narg('event_type')::text)
  AND (sqlc.narg('occurred_from')::timestamptz IS NULL OR occurred_at >= sqlc.narg('occurred_from')::timestamptz)
  AND (sqlc.narg('occurred_to')::timestamptz IS NULL OR occurred_at <= sqlc.narg('occurred_to')::timestamptz);

-- Background task center queries (every query explicitly scopes by workspace_id = $1).

-- name: CreateBackgroundTask :one
INSERT INTO system.background_tasks (
    id,
    workspace_id,
    operation_id,
    kind,
    queue,
    title,
    status,
    current_step,
    progress,
    resource_type,
    resource_id,
    project_id,
    idea_id,
    actor_id,
    payload
) VALUES ($2, $1, $3, $4, $5, $6, 'queued', $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING id, workspace_id, operation_id, kind, queue, title, status, current_step, progress, resource_type, resource_id, project_id, idea_id, actor_id, river_job_id, payload, result, error_code, error_message, attempts, started_at, finished_at, cancel_requested_at, cancel_requested_by, created_at, updated_at;

-- name: AttachBackgroundTaskRiverJob :one
UPDATE system.background_tasks
SET river_job_id = $3, updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, operation_id, kind, queue, title, status, current_step, progress, resource_type, resource_id, project_id, idea_id, actor_id, river_job_id, payload, result, error_code, error_message, attempts, started_at, finished_at, cancel_requested_at, cancel_requested_by, created_at, updated_at;

-- name: GetBackgroundTask :one
SELECT id, workspace_id, operation_id, kind, queue, title, status, current_step, progress, resource_type, resource_id, project_id, idea_id, actor_id, river_job_id, payload, result, error_code, error_message, attempts, started_at, finished_at, cancel_requested_at, cancel_requested_by, created_at, updated_at
FROM system.background_tasks
WHERE workspace_id = $1 AND id = $2;

-- name: LockBackgroundTask :one
SELECT id, workspace_id, operation_id, kind, queue, title, status, current_step, progress, resource_type, resource_id, project_id, idea_id, actor_id, river_job_id, payload, result, error_code, error_message, attempts, started_at, finished_at, cancel_requested_at, cancel_requested_by, created_at, updated_at
FROM system.background_tasks
WHERE workspace_id = $1 AND id = $2
FOR UPDATE;

-- name: UpdateBackgroundTaskState :one
UPDATE system.background_tasks
SET
    status = $3,
    current_step = $4,
    progress = $5,
    result = $6,
    error_code = $7,
    error_message = $8,
    attempts = $9,
    started_at = $10,
    finished_at = $11,
    cancel_requested_at = $12,
    cancel_requested_by = $13,
    updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, operation_id, kind, queue, title, status, current_step, progress, resource_type, resource_id, project_id, idea_id, actor_id, river_job_id, payload, result, error_code, error_message, attempts, started_at, finished_at, cancel_requested_at, cancel_requested_by, created_at, updated_at;

-- name: ListBackgroundTasks :many
SELECT id, workspace_id, operation_id, kind, queue, title, status, current_step, progress, resource_type, resource_id, project_id, idea_id, actor_id, river_job_id, payload, result, error_code, error_message, attempts, started_at, finished_at, cancel_requested_at, cancel_requested_by, created_at, updated_at
FROM system.background_tasks
WHERE workspace_id = $1
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('kind')::text IS NULL OR kind = sqlc.narg('kind')::text)
  AND (sqlc.narg('project_id')::text IS NULL OR project_id = sqlc.narg('project_id')::text)
  AND (sqlc.narg('idea_id')::text IS NULL OR idea_id = sqlc.narg('idea_id')::text)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit_rows')::int
OFFSET sqlc.arg('offset_rows')::int;

-- name: CountBackgroundTasks :one
SELECT COUNT(*)::bigint
FROM system.background_tasks
WHERE workspace_id = $1
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('kind')::text IS NULL OR kind = sqlc.narg('kind')::text)
  AND (sqlc.narg('project_id')::text IS NULL OR project_id = sqlc.narg('project_id')::text)
  AND (sqlc.narg('idea_id')::text IS NULL OR idea_id = sqlc.narg('idea_id')::text);
