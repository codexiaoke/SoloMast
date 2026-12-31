-- Unified message center and external notification channel queries.

-- name: ListMessages :many
SELECT
    m.id,
    m.workspace_id,
    w.name AS workspace_name,
    m.recipient_user_id,
    m.category,
    m.event_type,
    m.severity,
    m.title,
    m.body,
    m.link_path,
    m.resource_type,
    m.resource_id,
    m.read_at,
    m.acknowledged_at,
    m.created_at
FROM notify.messages m
JOIN access.workspaces w ON w.id = m.workspace_id
JOIN access.workspace_members wm ON wm.workspace_id = m.workspace_id AND wm.user_id = m.recipient_user_id
WHERE m.recipient_user_id = sqlc.arg(recipient_user_id)
  AND (sqlc.arg(workspace_id)::text = '' OR m.workspace_id = sqlc.arg(workspace_id)::text)
  AND (sqlc.arg(category)::text = '' OR m.category = sqlc.arg(category)::text)
  AND (NOT sqlc.arg(unread_only)::boolean OR m.read_at IS NULL)
ORDER BY m.created_at DESC, m.id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: CountMessages :one
SELECT COUNT(*)::bigint
FROM notify.messages m
JOIN access.workspace_members wm ON wm.workspace_id = m.workspace_id AND wm.user_id = m.recipient_user_id
WHERE m.recipient_user_id = sqlc.arg(recipient_user_id)
  AND (sqlc.arg(workspace_id)::text = '' OR m.workspace_id = sqlc.arg(workspace_id)::text)
  AND (sqlc.arg(category)::text = '' OR m.category = sqlc.arg(category)::text)
  AND (NOT sqlc.arg(unread_only)::boolean OR m.read_at IS NULL);

-- name: CountUnreadMessages :one
SELECT COUNT(*)::bigint
FROM notify.messages m
JOIN access.workspace_members wm ON wm.workspace_id = m.workspace_id AND wm.user_id = m.recipient_user_id
WHERE m.recipient_user_id = sqlc.arg(recipient_user_id)
  AND (sqlc.arg(workspace_id)::text = '' OR m.workspace_id = sqlc.arg(workspace_id)::text)
  AND m.read_at IS NULL;

-- name: MarkMessageRead :one
WITH updated AS (
    UPDATE notify.messages AS m
    SET read_at = COALESCE(m.read_at, NOW())
    FROM access.workspace_members wm
    WHERE m.id = $1
      AND m.recipient_user_id = $2
      AND wm.workspace_id = m.workspace_id
      AND wm.user_id = m.recipient_user_id
    RETURNING
        m.id, m.workspace_id, m.recipient_user_id, m.category, m.event_type,
        m.severity, m.title, m.body, m.link_path, m.resource_type, m.resource_id,
        m.read_at, m.acknowledged_at, m.created_at
)
SELECT
    u.id, u.workspace_id, w.name AS workspace_name, u.recipient_user_id,
    u.category, u.event_type, u.severity, u.title, u.body, u.link_path,
    u.resource_type, u.resource_id, u.read_at, u.acknowledged_at, u.created_at
FROM updated u
JOIN access.workspaces w ON w.id = u.workspace_id;

-- name: AcknowledgeMessage :one
WITH updated AS (
    UPDATE notify.messages AS m
    SET
        read_at = COALESCE(m.read_at, NOW()),
        acknowledged_at = COALESCE(m.acknowledged_at, NOW())
    FROM access.workspace_members wm
    WHERE m.id = $1
      AND m.recipient_user_id = $2
      AND wm.workspace_id = m.workspace_id
      AND wm.user_id = m.recipient_user_id
    RETURNING
        m.id, m.workspace_id, m.recipient_user_id, m.category, m.event_type,
        m.severity, m.title, m.body, m.link_path, m.resource_type, m.resource_id,
        m.read_at, m.acknowledged_at, m.created_at
)
SELECT
    u.id, u.workspace_id, w.name AS workspace_name, u.recipient_user_id,
    u.category, u.event_type, u.severity, u.title, u.body, u.link_path,
    u.resource_type, u.resource_id, u.read_at, u.acknowledged_at, u.created_at
FROM updated u
JOIN access.workspaces w ON w.id = u.workspace_id;

-- name: MarkAllMessagesRead :execrows
UPDATE notify.messages AS m
SET read_at = NOW()
FROM access.workspace_members wm
WHERE m.recipient_user_id = sqlc.arg(recipient_user_id)
  AND wm.workspace_id = m.workspace_id
  AND wm.user_id = m.recipient_user_id
  AND (sqlc.arg(workspace_id)::text = '' OR m.workspace_id = sqlc.arg(workspace_id)::text)
  AND m.read_at IS NULL;

-- name: InsertMessage :exec
INSERT INTO notify.messages (
    id, workspace_id, recipient_user_id, category, event_type, severity,
    title, body, link_path, resource_type, resource_id, created_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: ListWorkspaceMemberIDs :many
SELECT wm.user_id
FROM access.workspace_members wm
JOIN access.users u ON u.id = wm.user_id
WHERE wm.workspace_id = $1
  AND u.is_active = TRUE
ORDER BY wm.user_id ASC;

-- name: ListChannels :many
SELECT
    id, workspace_id, created_by, name, kind, enabled, events, min_severity,
    target_summary, last_status, last_error, last_tested_at, created_at, updated_at
FROM notify.channels
WHERE workspace_id = $1
ORDER BY created_at DESC, id DESC;

-- name: ListEnabledChannels :many
SELECT
    id, workspace_id, created_by, name, kind, enabled, events, min_severity,
    target_summary, secret_envelope, last_status, last_error, last_tested_at, created_at, updated_at
FROM notify.channels
WHERE workspace_id = $1 AND enabled = TRUE
ORDER BY created_at ASC, id ASC;

-- name: GetChannel :one
SELECT
    id, workspace_id, created_by, name, kind, enabled, events, min_severity,
    target_summary, secret_envelope, last_status, last_error, last_tested_at, created_at, updated_at
FROM notify.channels
WHERE workspace_id = $1 AND id = $2;

-- name: CreateChannel :one
INSERT INTO notify.channels (
    id, workspace_id, created_by, name, kind, enabled, events, min_severity,
    target_summary, secret_envelope
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING
    id, workspace_id, created_by, name, kind, enabled, events, min_severity,
    target_summary, last_status, last_error, last_tested_at, created_at, updated_at;

-- name: UpdateChannel :one
UPDATE notify.channels AS c
SET
    name = $3,
    enabled = $4,
    events = $5,
    min_severity = $6,
    target_summary = $7,
    secret_envelope = $8,
    updated_at = NOW()
WHERE c.workspace_id = $1 AND c.id = $2
RETURNING
    c.id, c.workspace_id, c.created_by, c.name, c.kind, c.enabled, c.events, c.min_severity,
    c.target_summary, c.last_status, c.last_error, c.last_tested_at, c.created_at, c.updated_at;

-- name: DeleteChannel :execrows
DELETE FROM notify.channels
WHERE workspace_id = $1 AND id = $2;

-- name: UpdateChannelStatus :exec
UPDATE notify.channels AS c
SET
    last_status = $3,
    last_error = $4,
    last_tested_at = COALESCE(sqlc.narg(last_tested_at)::timestamptz, c.last_tested_at),
    updated_at = NOW()
WHERE c.workspace_id = $1 AND c.id = $2;

-- name: InsertDelivery :one
WITH inserted AS (
    INSERT INTO notify.deliveries (
        id, workspace_id, channel_id, message_id, event_type, title,
        status, attempt_count, http_status, error_message, created_at, delivered_at
    ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
    RETURNING
        id, workspace_id, channel_id, message_id, event_type, title,
        status, attempt_count, http_status, error_message, created_at, delivered_at
)
SELECT
    d.id, d.workspace_id, d.channel_id, c.name AS channel_name, c.kind AS channel_kind,
    d.message_id, d.event_type, d.title, d.status, d.attempt_count, d.http_status,
    d.error_message, d.created_at, d.delivered_at
FROM inserted d
JOIN notify.channels c ON c.id = d.channel_id;

-- name: ListDeliveries :many
SELECT
    d.id, d.workspace_id, d.channel_id, c.name AS channel_name, c.kind AS channel_kind,
    d.message_id, d.event_type, d.title, d.status, d.attempt_count, d.http_status,
    d.error_message, d.created_at, d.delivered_at
FROM notify.deliveries d
JOIN notify.channels c ON c.id = d.channel_id
WHERE d.workspace_id = sqlc.arg(workspace_id)
  AND (sqlc.arg(channel_id)::text = '' OR d.channel_id = sqlc.arg(channel_id)::text)
  AND (sqlc.arg(status)::text = '' OR d.status = sqlc.arg(status)::text)
ORDER BY d.created_at DESC, d.id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: CountDeliveries :one
SELECT COUNT(*)::bigint
FROM notify.deliveries d
WHERE d.workspace_id = sqlc.arg(workspace_id)
  AND (sqlc.arg(channel_id)::text = '' OR d.channel_id = sqlc.arg(channel_id)::text)
  AND (sqlc.arg(status)::text = '' OR d.status = sqlc.arg(status)::text);

-- name: GetDelivery :one
SELECT
    d.id, d.workspace_id, d.channel_id, c.name AS channel_name, c.kind AS channel_kind,
    d.message_id, d.event_type, d.title, d.status, d.attempt_count, d.http_status,
    d.error_message, d.created_at, d.delivered_at
FROM notify.deliveries d
JOIN notify.channels c ON c.id = d.channel_id
WHERE d.workspace_id = $1 AND d.id = $2;

-- name: RecordDeliveryResult :one
WITH updated AS (
    UPDATE notify.deliveries AS d
    SET
        status = $3,
        attempt_count = d.attempt_count + 1,
        http_status = $4,
        error_message = $5,
        delivered_at = COALESCE(sqlc.narg(delivered_at)::timestamptz, d.delivered_at)
    WHERE d.workspace_id = $1 AND d.id = $2
    RETURNING
        d.id, d.workspace_id, d.channel_id, d.message_id, d.event_type, d.title,
        d.status, d.attempt_count, d.http_status, d.error_message, d.created_at, d.delivered_at
)
SELECT
    u.id, u.workspace_id, u.channel_id, c.name AS channel_name, c.kind AS channel_kind,
    u.message_id, u.event_type, u.title, u.status, u.attempt_count, u.http_status,
    u.error_message, u.created_at, u.delivered_at
FROM updated u
JOIN notify.channels c ON c.id = u.channel_id;

-- name: RequeueDelivery :one
WITH updated AS (
    UPDATE notify.deliveries AS d
    SET
        status = 'queued',
        error_message = ''
    WHERE d.workspace_id = $1 AND d.id = $2
    RETURNING
        d.id, d.workspace_id, d.channel_id, d.message_id, d.event_type, d.title,
        d.status, d.attempt_count, d.http_status, d.error_message, d.created_at, d.delivered_at
)
SELECT
    u.id, u.workspace_id, u.channel_id, c.name AS channel_name, c.kind AS channel_kind,
    u.message_id, u.event_type, u.title, u.status, u.attempt_count, u.http_status,
    u.error_message, u.created_at, u.delivered_at
FROM updated u
JOIN notify.channels c ON c.id = u.channel_id;
