-- Access domain SQL queries covering bootstrap settings, users, TOTP,
-- sessions, login challenges, workspace memberships, secrets, and security audit logs.

-- name: GetSystemSettings :one
SELECT id, admin_entry_path, bootstrapped_at, bootstrapped_by, default_workspace_id, created_at, updated_at
FROM access.system_settings
WHERE id = 1;

-- name: InsertSystemSettings :one
INSERT INTO access.system_settings (
    id,
    admin_entry_path,
    bootstrapped_at,
    bootstrapped_by,
    default_workspace_id
) VALUES (1, $1, $2, $3, $4)
RETURNING id, admin_entry_path, bootstrapped_at, bootstrapped_by, default_workspace_id, created_at, updated_at;

-- name: CreateUser :one
INSERT INTO access.users (
    id,
    username,
    display_name,
    password_hash,
    role,
    is_active
) VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, username, display_name, password_hash, role, is_active, created_at, updated_at;

-- name: GetUserByID :one
SELECT id, username, display_name, password_hash, role, is_active, created_at, updated_at
FROM access.users
WHERE id = $1;

-- name: GetUserByUsername :one
SELECT id, username, display_name, password_hash, role, is_active, created_at, updated_at
FROM access.users
WHERE LOWER(username) = LOWER($1);

-- name: CreateWorkspace :one
INSERT INTO access.workspaces (
    id,
    slug,
    name,
    kind
) VALUES ($1, $2, $3, $4)
RETURNING id, slug, name, kind, created_at, updated_at;

-- name: InsertWorkspaceMember :one
INSERT INTO access.workspace_members (
    workspace_id,
    user_id,
    role
) VALUES ($1, $2, $3)
RETURNING workspace_id, user_id, role, created_at;

-- name: GetWorkspaceMember :one
SELECT workspace_id, user_id, role, created_at
FROM access.workspace_members
WHERE workspace_id = $1 AND user_id = $2;

-- name: ListWorkspacesForUser :many
SELECT
    w.id,
    w.slug,
    w.name,
    w.kind,
    wm.role,
    w.created_at,
    w.updated_at
FROM access.workspaces w
JOIN access.workspace_members wm ON wm.workspace_id = w.id
WHERE wm.user_id = $1
ORDER BY (w.kind = 'personal') DESC, w.created_at ASC, w.id ASC;

-- name: GetWorkspaceForUser :one
SELECT
    w.id,
    w.slug,
    w.name,
    w.kind,
    wm.role,
    w.created_at,
    w.updated_at
FROM access.workspaces w
JOIN access.workspace_members wm ON wm.workspace_id = w.id
WHERE w.id = $1 AND wm.user_id = $2;

-- name: GetUserTOTP :one
SELECT user_id, secret_ciphertext, enabled, recovery_codes_hash, last_used_step, confirmed_at, created_at, updated_at
FROM access.user_totp
WHERE user_id = $1;

-- name: UpsertPendingUserTOTP :one
INSERT INTO access.user_totp (
    user_id,
    secret_ciphertext,
    enabled,
    recovery_codes_hash,
    last_used_step,
    confirmed_at
) VALUES ($1, $2, FALSE, '{}', NULL, NULL)
ON CONFLICT (user_id) DO UPDATE
SET
    secret_ciphertext = EXCLUDED.secret_ciphertext,
    enabled = FALSE,
    recovery_codes_hash = '{}',
    last_used_step = NULL,
    confirmed_at = NULL,
    updated_at = NOW()
WHERE user_totp.enabled = FALSE
RETURNING user_id, secret_ciphertext, enabled, recovery_codes_hash, last_used_step, confirmed_at, created_at, updated_at;

-- name: ConfirmUserTOTP :one
UPDATE access.user_totp
SET
    enabled = TRUE,
    recovery_codes_hash = $2,
    last_used_step = $3,
    confirmed_at = $4,
    updated_at = NOW()
WHERE user_id = $1 AND enabled = FALSE
RETURNING user_id, secret_ciphertext, enabled, recovery_codes_hash, last_used_step, confirmed_at, created_at, updated_at;

-- name: UpdateUserTOTPLastUsedStep :execrows
UPDATE access.user_totp
SET
    last_used_step = $2,
    updated_at = NOW()
WHERE user_id = $1 AND enabled = TRUE AND (last_used_step IS NULL OR last_used_step < $2);

-- name: UpdateUserTOTPRecoveryCodes :exec
UPDATE access.user_totp
SET
    recovery_codes_hash = $2,
    updated_at = NOW()
WHERE user_id = $1 AND enabled = TRUE;

-- name: DeleteUserTOTP :execrows
DELETE FROM access.user_totp
WHERE user_id = $1;

-- name: CreateUserSession :one
INSERT INTO access.user_sessions (
    id,
    user_id,
    token_hash,
    user_agent,
    ip_addr,
    expires_at,
    last_seen_at
) VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, user_id, token_hash, user_agent, ip_addr, expires_at, revoked_at, last_seen_at, created_at;

-- name: GetActiveSessionByTokenHash :one
SELECT id, user_id, token_hash, user_agent, ip_addr, expires_at, revoked_at, last_seen_at, created_at
FROM access.user_sessions
WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > $2;

-- name: TouchUserSession :exec
UPDATE access.user_sessions
SET last_seen_at = $2
WHERE id = $1 AND revoked_at IS NULL;

-- name: ListActiveUserSessions :many
SELECT id, user_id, token_hash, user_agent, ip_addr, expires_at, revoked_at, last_seen_at, created_at
FROM access.user_sessions
WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > $2
ORDER BY created_at DESC, id DESC;

-- name: RevokeUserSession :execrows
UPDATE access.user_sessions
SET revoked_at = $3
WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL;

-- name: RevokeAllUserSessions :exec
UPDATE access.user_sessions
SET revoked_at = $2
WHERE user_id = $1 AND revoked_at IS NULL;

-- name: CreateAuthChallenge :one
INSERT INTO access.auth_challenges (
    token_hash,
    user_id,
    purpose,
    ip_addr,
    user_agent,
    expires_at
) VALUES ($1, $2, $3, $4, $5, $6)
RETURNING token_hash, user_id, purpose, ip_addr, user_agent, attempts, expires_at, consumed_at, created_at;

-- name: GetAuthChallengeByTokenHash :one
SELECT token_hash, user_id, purpose, ip_addr, user_agent, attempts, expires_at, consumed_at, created_at
FROM access.auth_challenges
WHERE token_hash = $1;

-- name: IncrementAuthChallengeAttempts :one
UPDATE access.auth_challenges
SET attempts = attempts + 1
WHERE token_hash = $1 AND consumed_at IS NULL
RETURNING attempts;

-- name: ConsumeAuthChallenge :execrows
UPDATE access.auth_challenges
SET consumed_at = $2
WHERE token_hash = $1 AND consumed_at IS NULL AND expires_at > $2;

-- name: InsertAuditLog :exec
INSERT INTO access.audit_logs (
    id,
    workspace_id,
    operation_id,
    actor_id,
    action,
    target_type,
    target_id,
    result,
    ip_addr,
    details
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- Secret vault queries (every query explicitly scopes by workspace_id = $1).

-- name: CreateSecret :one
INSERT INTO access.secrets (
    id,
    workspace_id,
    scope,
    owner_user_id,
    name,
    kind,
    description,
    ciphertext,
    hint,
    created_by
) VALUES ($2, $1, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, workspace_id, scope, owner_user_id, name, kind, description, ciphertext, hint, created_by, created_at, updated_at;

-- name: GetSecret :one
SELECT id, workspace_id, scope, owner_user_id, name, kind, description, ciphertext, hint, created_by, created_at, updated_at
FROM access.secrets
WHERE workspace_id = $1 AND id = $2;

-- name: ListSecretsVisibleToUser :many
SELECT id, workspace_id, scope, owner_user_id, name, kind, description, hint, created_by, created_at, updated_at
FROM access.secrets
WHERE workspace_id = $1
  AND (scope <> 'personal' OR owner_user_id = $2)
  AND (sqlc.narg('kind')::text IS NULL OR kind = sqlc.narg('kind')::text)
ORDER BY updated_at DESC, id DESC;

-- name: DeleteSecret :execrows
DELETE FROM access.secrets
WHERE workspace_id = $1 AND id = $2;

-- name: UpdateUserPassword :execrows
UPDATE access.users
SET password_hash = $2, updated_at = NOW()
WHERE id = $1 AND is_active = TRUE;

-- name: RevokeOtherUserSessions :execrows
UPDATE access.user_sessions
SET revoked_at = $3
WHERE user_id = $1 AND id <> $2 AND revoked_at IS NULL;

-- name: ListAuditLogs :many
SELECT
    a.id,
    a.workspace_id,
    a.operation_id,
    a.actor_id,
    COALESCE(u.username, '')::text AS actor_username,
    COALESCE(u.display_name, '')::text AS actor_display_name,
    a.action,
    a.target_type,
    a.target_id,
    a.result,
    a.ip_addr,
    a.details,
    a.created_at
FROM access.audit_logs a
LEFT JOIN access.users u ON u.id = a.actor_id
WHERE (
    a.workspace_id = sqlc.arg(workspace_id)
    OR (
        a.workspace_id IS NULL
        AND (sqlc.arg(include_global_auth)::boolean OR a.actor_id = sqlc.arg(actor_id))
    )
)
  AND (sqlc.arg(action_prefix)::text = '' OR a.action ILIKE sqlc.arg(action_prefix)::text || '%')
  AND (sqlc.arg(result_filter)::text = '' OR a.result = sqlc.arg(result_filter)::text)
  AND (
      sqlc.arg(query)::text = ''
      OR a.action ILIKE '%' || sqlc.arg(query)::text || '%'
      OR a.target_type ILIKE '%' || sqlc.arg(query)::text || '%'
      OR a.target_id ILIKE '%' || sqlc.arg(query)::text || '%'
      OR a.ip_addr ILIKE '%' || sqlc.arg(query)::text || '%'
      OR COALESCE(u.username, '') ILIKE '%' || sqlc.arg(query)::text || '%'
  )
ORDER BY a.created_at DESC, a.id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: CountAuditLogs :one
SELECT COUNT(*)::bigint
FROM access.audit_logs a
LEFT JOIN access.users u ON u.id = a.actor_id
WHERE (
    a.workspace_id = sqlc.arg(workspace_id)
    OR (
        a.workspace_id IS NULL
        AND (sqlc.arg(include_global_auth)::boolean OR a.actor_id = sqlc.arg(actor_id))
    )
)
  AND (sqlc.arg(action_prefix)::text = '' OR a.action ILIKE sqlc.arg(action_prefix)::text || '%')
  AND (sqlc.arg(result_filter)::text = '' OR a.result = sqlc.arg(result_filter)::text)
  AND (
      sqlc.arg(query)::text = ''
      OR a.action ILIKE '%' || sqlc.arg(query)::text || '%'
      OR a.target_type ILIKE '%' || sqlc.arg(query)::text || '%'
      OR a.target_id ILIKE '%' || sqlc.arg(query)::text || '%'
      OR a.ip_addr ILIKE '%' || sqlc.arg(query)::text || '%'
      OR COALESCE(u.username, '') ILIKE '%' || sqlc.arg(query)::text || '%'
  );
