-- Application error tracking center SQL queries (errtrack schema).

-- name: ListSources :many
SELECT
    s.id, s.workspace_id, s.project_id, p.name AS project_name, p.slug AS project_slug,
    s.enabled, s.ingest_key_prefix, s.daily_limit, s.retention_days, s.sample_rate,
    s.notify_on_new, s.notify_on_regression, s.allowed_origins,
    CASE WHEN s.quota_date = CURRENT_DATE THEN s.events_today ELSE 0 END::integer AS events_today,
    CASE WHEN s.quota_date = CURRENT_DATE THEN s.dropped_today ELSE 0 END::integer AS dropped_today,
    s.quota_date, s.created_at, s.updated_at
FROM errtrack.sources s
JOIN projects.projects p ON p.id = s.project_id
WHERE s.workspace_id = $1
ORDER BY p.name ASC, s.id ASC;

-- name: GetSourceByProject :one
SELECT
    s.id, s.workspace_id, s.project_id, p.name AS project_name, p.slug AS project_slug,
    s.enabled, s.ingest_key_prefix, s.daily_limit, s.retention_days, s.sample_rate,
    s.notify_on_new, s.notify_on_regression, s.allowed_origins,
    CASE WHEN s.quota_date = CURRENT_DATE THEN s.events_today ELSE 0 END::integer AS events_today,
    CASE WHEN s.quota_date = CURRENT_DATE THEN s.dropped_today ELSE 0 END::integer AS dropped_today,
    s.quota_date, s.created_at, s.updated_at
FROM errtrack.sources s
JOIN projects.projects p ON p.id = s.project_id
WHERE s.workspace_id = $1 AND s.project_id = $2;

-- name: GetSourceByKeyHash :one
SELECT
    s.id, s.workspace_id, s.project_id, p.name AS project_name, p.slug AS project_slug,
    s.enabled, s.ingest_key_prefix, s.daily_limit, s.retention_days, s.sample_rate,
    s.notify_on_new, s.notify_on_regression, s.allowed_origins,
    CASE WHEN s.quota_date = CURRENT_DATE THEN s.events_today ELSE 0 END::integer AS events_today,
    CASE WHEN s.quota_date = CURRENT_DATE THEN s.dropped_today ELSE 0 END::integer AS dropped_today,
    s.quota_date, s.created_at, s.updated_at
FROM errtrack.sources s
JOIN projects.projects p ON p.id = s.project_id
WHERE s.ingest_key_hash = $1;

-- name: UpsertSource :one
WITH saved AS (
    INSERT INTO errtrack.sources (
        id, workspace_id, project_id, enabled, ingest_key_hash, ingest_key_prefix,
        daily_limit, retention_days, sample_rate, notify_on_new, notify_on_regression,
        allowed_origins
    ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
    ON CONFLICT (workspace_id, project_id) DO UPDATE
    SET
        enabled = EXCLUDED.enabled,
        daily_limit = EXCLUDED.daily_limit,
        retention_days = EXCLUDED.retention_days,
        sample_rate = EXCLUDED.sample_rate,
        notify_on_new = EXCLUDED.notify_on_new,
        notify_on_regression = EXCLUDED.notify_on_regression,
        allowed_origins = EXCLUDED.allowed_origins,
        updated_at = NOW()
    RETURNING
        id, workspace_id, project_id, enabled, ingest_key_prefix, daily_limit, retention_days,
        sample_rate, notify_on_new, notify_on_regression, allowed_origins, events_today, dropped_today, quota_date,
        created_at, updated_at, (xmax = 0) AS inserted
)
SELECT
    s.id, s.workspace_id, s.project_id, p.name AS project_name, p.slug AS project_slug,
    s.enabled, s.ingest_key_prefix, s.daily_limit, s.retention_days, s.sample_rate,
    s.notify_on_new, s.notify_on_regression, s.allowed_origins,
    CASE WHEN s.quota_date = CURRENT_DATE THEN s.events_today ELSE 0 END::integer AS events_today,
    CASE WHEN s.quota_date = CURRENT_DATE THEN s.dropped_today ELSE 0 END::integer AS dropped_today,
    s.quota_date, s.created_at, s.updated_at, s.inserted
FROM saved s
JOIN projects.projects p ON p.id = s.project_id;

-- name: RotateSourceKey :one
WITH updated AS (
    UPDATE errtrack.sources AS s
    SET
        ingest_key_hash = $3,
        ingest_key_prefix = $4,
        updated_at = NOW()
    WHERE s.workspace_id = $1 AND s.project_id = $2
    RETURNING
        s.id, s.workspace_id, s.project_id, s.enabled, s.ingest_key_prefix, s.daily_limit,
        s.retention_days, s.sample_rate, s.notify_on_new, s.notify_on_regression, s.allowed_origins,
        s.events_today, s.dropped_today, s.quota_date, s.created_at, s.updated_at
)
SELECT
    s.id, s.workspace_id, s.project_id, p.name AS project_name, p.slug AS project_slug,
    s.enabled, s.ingest_key_prefix, s.daily_limit, s.retention_days, s.sample_rate,
    s.notify_on_new, s.notify_on_regression, s.allowed_origins,
    CASE WHEN s.quota_date = CURRENT_DATE THEN s.events_today ELSE 0 END::integer AS events_today,
    CASE WHEN s.quota_date = CURRENT_DATE THEN s.dropped_today ELSE 0 END::integer AS dropped_today,
    s.quota_date, s.created_at, s.updated_at
FROM updated s
JOIN projects.projects p ON p.id = s.project_id;

-- name: LockSourceForQuota :one
SELECT id, daily_limit, events_today, dropped_today, quota_date
FROM errtrack.sources
WHERE id = $1
FOR UPDATE;

-- name: IncrementSourceAccepted :exec
UPDATE errtrack.sources AS s
SET
    events_today = CASE WHEN s.quota_date = CURRENT_DATE THEN s.events_today + 1 ELSE 1 END,
    dropped_today = CASE WHEN s.quota_date = CURRENT_DATE THEN s.dropped_today ELSE 0 END,
    quota_date = CURRENT_DATE,
    updated_at = NOW()
WHERE s.id = $1;

-- name: IncrementSourceDropped :exec
UPDATE errtrack.sources AS s
SET
    events_today = CASE WHEN s.quota_date = CURRENT_DATE THEN s.events_today ELSE 0 END,
    dropped_today = CASE WHEN s.quota_date = CURRENT_DATE THEN s.dropped_today + 1 ELSE 1 END,
    quota_date = CURRENT_DATE,
    updated_at = NOW()
WHERE s.id = $1;

-- name: FindDedupEvent :one
SELECT e.id AS event_id, e.issue_id, i.short_code
FROM errtrack.events e
JOIN errtrack.issues i ON i.id = e.issue_id
WHERE e.workspace_id = $1 AND e.project_id = $2 AND e.client_event_id = $3;

-- name: LockIssueByFingerprint :one
SELECT
    i.id, i.workspace_id, i.project_id, p.name AS project_name, p.slug AS project_slug,
    i.fingerprint, i.short_code, i.exception_type, i.title, i.culprit, i.level,
    i.platform, i.environment, i.status, i.is_test, i.event_count,
    i.affected_users_known, i.affected_users_count, i.first_release, i.last_release,
    i.resolved_release, i.linked_work_item_id, i.linked_commit, i.notes,
    i.first_seen_at, i.last_seen_at, i.created_at, i.updated_at
FROM errtrack.issues i
JOIN projects.projects p ON p.id = i.project_id
WHERE i.workspace_id = $1 AND i.project_id = $2 AND i.fingerprint = $3 AND i.is_test = $4
FOR UPDATE OF i;

-- name: InsertIssue :one
WITH inserted AS (
    INSERT INTO errtrack.issues (
        id, workspace_id, project_id, fingerprint, short_code, exception_type, title, culprit,
        level, platform, environment, status, is_test, event_count,
        affected_users_known, affected_users_count, first_release, last_release,
        first_seen_at, last_seen_at
    ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, 1, $14, $15, $16, $17, $18, $19)
    RETURNING *
)
SELECT
    i.id, i.workspace_id, i.project_id, p.name AS project_name, p.slug AS project_slug,
    i.fingerprint, i.short_code, i.exception_type, i.title, i.culprit, i.level,
    i.platform, i.environment, i.status, i.is_test, i.event_count,
    i.affected_users_known, i.affected_users_count, i.first_release, i.last_release,
    i.resolved_release, i.linked_work_item_id, i.linked_commit, i.notes,
    i.first_seen_at, i.last_seen_at, i.created_at, i.updated_at
FROM inserted i
JOIN projects.projects p ON p.id = i.project_id;

-- name: InsertEvent :exec
INSERT INTO errtrack.events (
    id, workspace_id, project_id, issue_id, client_event_id, exception_type, message,
    stack_trace, level, platform, environment, release_version, channel, user_hash,
    tags, context, is_test, occurred_at, received_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19);

-- name: CountDistinctIssueUsers :one
SELECT COUNT(DISTINCT user_hash)::bigint
FROM errtrack.events
WHERE workspace_id = $1 AND issue_id = $2 AND user_hash <> '';

-- name: UpdateIssueOnIngest :one
WITH updated AS (
    UPDATE errtrack.issues AS i
    SET
        event_count = i.event_count + 1,
        status = $3,
        level = $4,
        last_release = CASE WHEN $5::text <> '' THEN $5::text ELSE i.last_release END,
        last_seen_at = GREATEST(i.last_seen_at, $6::timestamptz),
        affected_users_known = i.affected_users_known OR $7::boolean,
        affected_users_count = $8,
        updated_at = NOW()
    WHERE i.workspace_id = $1 AND i.id = $2
    RETURNING *
)
SELECT
    i.id, i.workspace_id, i.project_id, p.name AS project_name, p.slug AS project_slug,
    i.fingerprint, i.short_code, i.exception_type, i.title, i.culprit, i.level,
    i.platform, i.environment, i.status, i.is_test, i.event_count,
    i.affected_users_known, i.affected_users_count, i.first_release, i.last_release,
    i.resolved_release, i.linked_work_item_id, i.linked_commit, i.notes,
    i.first_seen_at, i.last_seen_at, i.created_at, i.updated_at
FROM updated i
JOIN projects.projects p ON p.id = i.project_id;

-- name: ListIssues :many
SELECT
    i.id, i.workspace_id, i.project_id, p.name AS project_name, p.slug AS project_slug,
    i.fingerprint, i.short_code, i.exception_type, i.title, i.culprit, i.level,
    i.platform, i.environment, i.status, i.is_test, i.event_count,
    i.affected_users_known, i.affected_users_count, i.first_release, i.last_release,
    i.resolved_release, i.linked_work_item_id, i.linked_commit, i.notes,
    i.first_seen_at, i.last_seen_at, i.created_at, i.updated_at
FROM errtrack.issues i
JOIN projects.projects p ON p.id = i.project_id
WHERE i.workspace_id = sqlc.arg(workspace_id)
  AND (sqlc.arg(project_id)::text = '' OR i.project_id = sqlc.arg(project_id)::text)
  AND (sqlc.arg(status)::text = '' OR i.status = sqlc.arg(status)::text)
  AND (sqlc.arg(level)::text = '' OR i.level = sqlc.arg(level)::text)
  AND (sqlc.arg(platform)::text = '' OR i.platform = sqlc.arg(platform)::text)
  AND (sqlc.arg(environment)::text = '' OR i.environment = sqlc.arg(environment)::text)
  AND (sqlc.arg(release_version)::text = '' OR i.last_release = sqlc.arg(release_version)::text OR i.first_release = sqlc.arg(release_version)::text)
  AND (sqlc.arg(include_test)::boolean OR i.is_test = FALSE)
  AND (
      sqlc.arg(query)::text = ''
      OR i.title ILIKE '%' || sqlc.arg(query)::text || '%'
      OR i.short_code ILIKE '%' || sqlc.arg(query)::text || '%'
      OR i.culprit ILIKE '%' || sqlc.arg(query)::text || '%'
      OR i.exception_type ILIKE '%' || sqlc.arg(query)::text || '%'
  )
ORDER BY i.last_seen_at DESC, i.id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: CountIssues :one
SELECT COUNT(*)::bigint
FROM errtrack.issues i
WHERE i.workspace_id = sqlc.arg(workspace_id)
  AND (sqlc.arg(project_id)::text = '' OR i.project_id = sqlc.arg(project_id)::text)
  AND (sqlc.arg(status)::text = '' OR i.status = sqlc.arg(status)::text)
  AND (sqlc.arg(level)::text = '' OR i.level = sqlc.arg(level)::text)
  AND (sqlc.arg(platform)::text = '' OR i.platform = sqlc.arg(platform)::text)
  AND (sqlc.arg(environment)::text = '' OR i.environment = sqlc.arg(environment)::text)
  AND (sqlc.arg(release_version)::text = '' OR i.last_release = sqlc.arg(release_version)::text OR i.first_release = sqlc.arg(release_version)::text)
  AND (sqlc.arg(include_test)::boolean OR i.is_test = FALSE)
  AND (
      sqlc.arg(query)::text = ''
      OR i.title ILIKE '%' || sqlc.arg(query)::text || '%'
      OR i.short_code ILIKE '%' || sqlc.arg(query)::text || '%'
      OR i.culprit ILIKE '%' || sqlc.arg(query)::text || '%'
      OR i.exception_type ILIKE '%' || sqlc.arg(query)::text || '%'
  );

-- name: GetWorkspaceSummaryStats :one
SELECT
    (SELECT COUNT(*)::bigint FROM errtrack.issues i WHERE i.workspace_id = $1 AND i.is_test = FALSE AND i.status = 'open') AS open_count,
    (SELECT COUNT(*)::bigint FROM errtrack.issues i WHERE i.workspace_id = $1 AND i.is_test = FALSE AND i.status = 'regressed') AS regressed_count,
    (SELECT COUNT(*)::bigint FROM errtrack.events e WHERE e.workspace_id = $1 AND e.is_test = FALSE AND e.received_at >= NOW() - INTERVAL '24 hours') AS events_24h,
    (SELECT COALESCE(SUM(CASE WHEN s.quota_date = CURRENT_DATE THEN s.dropped_today ELSE 0 END), 0)::bigint FROM errtrack.sources s WHERE s.workspace_id = $1) AS dropped_today;

-- name: GetIssue :one
SELECT
    i.id, i.workspace_id, i.project_id, p.name AS project_name, p.slug AS project_slug,
    i.fingerprint, i.short_code, i.exception_type, i.title, i.culprit, i.level,
    i.platform, i.environment, i.status, i.is_test, i.event_count,
    i.affected_users_known, i.affected_users_count, i.first_release, i.last_release,
    i.resolved_release, i.linked_work_item_id, i.linked_commit, i.notes,
    i.first_seen_at, i.last_seen_at, i.created_at, i.updated_at
FROM errtrack.issues i
JOIN projects.projects p ON p.id = i.project_id
WHERE i.workspace_id = $1 AND i.id = $2;

-- name: ListIssueEvents :many
SELECT
    id, workspace_id, project_id, issue_id, client_event_id, exception_type, message,
    stack_trace, level, platform, environment, release_version, channel, user_hash,
    tags, context, is_test, occurred_at, received_at
FROM errtrack.events
WHERE workspace_id = $1 AND issue_id = $2
ORDER BY occurred_at DESC, id DESC
LIMIT $3;

-- name: UpdateIssue :one
WITH updated AS (
    UPDATE errtrack.issues AS i
    SET
        status = $3,
        resolved_release = $4,
        linked_commit = $5,
        notes = $6,
        updated_at = NOW()
    WHERE i.workspace_id = $1 AND i.id = $2
    RETURNING *
)
SELECT
    i.id, i.workspace_id, i.project_id, p.name AS project_name, p.slug AS project_slug,
    i.fingerprint, i.short_code, i.exception_type, i.title, i.culprit, i.level,
    i.platform, i.environment, i.status, i.is_test, i.event_count,
    i.affected_users_known, i.affected_users_count, i.first_release, i.last_release,
    i.resolved_release, i.linked_work_item_id, i.linked_commit, i.notes,
    i.first_seen_at, i.last_seen_at, i.created_at, i.updated_at
FROM updated i
JOIN projects.projects p ON p.id = i.project_id;

-- name: LinkWorkItem :one
WITH updated AS (
    UPDATE errtrack.issues AS i
    SET
        linked_work_item_id = $3,
        status = $4,
        updated_at = NOW()
    WHERE i.workspace_id = $1 AND i.id = $2
    RETURNING *
)
SELECT
    i.id, i.workspace_id, i.project_id, p.name AS project_name, p.slug AS project_slug,
    i.fingerprint, i.short_code, i.exception_type, i.title, i.culprit, i.level,
    i.platform, i.environment, i.status, i.is_test, i.event_count,
    i.affected_users_known, i.affected_users_count, i.first_release, i.last_release,
    i.resolved_release, i.linked_work_item_id, i.linked_commit, i.notes,
    i.first_seen_at, i.last_seen_at, i.created_at, i.updated_at
FROM updated i
JOIN projects.projects p ON p.id = i.project_id;

-- name: DeleteIssue :execrows
DELETE FROM errtrack.issues
WHERE workspace_id = $1 AND id = $2;
