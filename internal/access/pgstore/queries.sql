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
    is_active,
    expires_at,
    must_change_password
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, username, display_name, password_hash, role, is_active, created_at, updated_at, expires_at, must_change_password;

-- name: GetUserByID :one
SELECT id, username, display_name, password_hash, role, is_active, created_at, updated_at, expires_at, must_change_password
FROM access.users
WHERE id = $1;

-- name: GetUserByUsername :one
SELECT id, username, display_name, password_hash, role, is_active, created_at, updated_at, expires_at, must_change_password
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
SET password_hash = $2, must_change_password = FALSE, updated_at = NOW()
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


-- Multi-user account administration, team workspaces, invitations, member groups, and project RBAC.

-- name: ListUsers :many
SELECT
    u.id,
    u.username,
    u.display_name,
    u.role,
    u.is_active,
    u.expires_at,
    u.must_change_password,
    u.created_at,
    u.updated_at,
    COALESCE(t.enabled, FALSE)::boolean AS totp_enabled,
    (SELECT COUNT(*)::bigint FROM access.workspace_members wm WHERE wm.user_id = u.id) AS workspace_count,
    (SELECT COUNT(*)::bigint FROM access.user_sessions s WHERE s.user_id = u.id AND s.revoked_at IS NULL AND s.expires_at > $1) AS active_session_count
FROM access.users u
LEFT JOIN access.user_totp t ON t.user_id = u.id
ORDER BY (u.role = 'super_admin') DESC, u.created_at ASC, u.id ASC;

-- name: UpdateUserAdmin :one
UPDATE access.users
SET
    display_name = $2,
    role = $3,
    is_active = $4,
    expires_at = $5,
    updated_at = NOW()
WHERE id = $1
RETURNING id, username, display_name, password_hash, role, is_active, created_at, updated_at, expires_at, must_change_password;

-- name: ResetUserPassword :execrows
UPDATE access.users
SET password_hash = $2, must_change_password = TRUE, updated_at = NOW()
WHERE id = $1;

-- name: GetWorkspaceByID :one
SELECT id, slug, name, kind, created_at, updated_at
FROM access.workspaces
WHERE id = $1;

-- name: UpdateWorkspaceName :one
UPDATE access.workspaces
SET name = $2, updated_at = NOW()
WHERE id = $1
RETURNING id, slug, name, kind, created_at, updated_at;

-- name: DeleteWorkspace :execrows
DELETE FROM access.workspaces
WHERE id = $1 AND kind = 'team';

-- name: ListWorkspaceMembers :many
SELECT
    wm.workspace_id,
    wm.user_id,
    u.username,
    u.display_name,
    u.role AS account_role,
    wm.role AS workspace_role,
    u.is_active,
    u.expires_at,
    u.must_change_password,
    wm.created_at AS joined_at
FROM access.workspace_members wm
JOIN access.users u ON u.id = wm.user_id
WHERE wm.workspace_id = $1
ORDER BY
    CASE wm.role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END,
    wm.created_at ASC,
    u.username ASC;

-- name: UpdateWorkspaceMemberRole :one
UPDATE access.workspace_members
SET role = $3
WHERE workspace_id = $1 AND user_id = $2
RETURNING workspace_id, user_id, role, created_at;

-- name: DeleteWorkspaceMember :execrows
DELETE FROM access.workspace_members
WHERE workspace_id = $1 AND user_id = $2;

-- name: DeleteUserGroupMembershipsInWorkspace :execrows
DELETE FROM access.member_group_members
WHERE workspace_id = $1 AND user_id = $2;

-- name: DeleteUserProjectAssignmentsInWorkspace :execrows
DELETE FROM access.project_role_assignments
WHERE workspace_id = $1 AND subject_type = 'user' AND subject_id = $2;

-- name: DeleteUserProjectOverridesInWorkspace :execrows
DELETE FROM access.project_permission_overrides
WHERE workspace_id = $1 AND user_id = $2;

-- name: CreateWorkspaceInvitation :one
INSERT INTO access.workspace_invitations (
    id,
    workspace_id,
    token_hash,
    role,
    account_role,
    target_username,
    note,
    expires_at,
    account_expires_at,
    created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, workspace_id, token_hash, role, account_role, target_username, note, expires_at, account_expires_at, created_by, accepted_by, accepted_at, revoked_at, created_at;

-- name: ListWorkspaceInvitations :many
SELECT
    i.id,
    i.workspace_id,
    w.name AS workspace_name,
    i.token_hash,
    i.role,
    i.account_role,
    i.target_username,
    i.note,
    i.expires_at,
    i.account_expires_at,
    i.created_by,
    COALESCE(u.username, '')::text AS created_by_name,
    i.accepted_by,
    i.accepted_at,
    i.revoked_at,
    i.created_at
FROM access.workspace_invitations i
JOIN access.workspaces w ON w.id = i.workspace_id
LEFT JOIN access.users u ON u.id = i.created_by
WHERE i.workspace_id = $1
ORDER BY i.created_at DESC, i.id DESC;

-- name: GetWorkspaceInvitationByTokenHash :one
SELECT
    i.id,
    i.workspace_id,
    w.name AS workspace_name,
    i.token_hash,
    i.role,
    i.account_role,
    i.target_username,
    i.note,
    i.expires_at,
    i.account_expires_at,
    i.created_by,
    COALESCE(u.username, '')::text AS created_by_name,
    i.accepted_by,
    i.accepted_at,
    i.revoked_at,
    i.created_at
FROM access.workspace_invitations i
JOIN access.workspaces w ON w.id = i.workspace_id
LEFT JOIN access.users u ON u.id = i.created_by
WHERE i.token_hash = $1;

-- name: AcceptWorkspaceInvitation :execrows
UPDATE access.workspace_invitations
SET accepted_by = $2, accepted_at = $3
WHERE id = $1 AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: RevokeWorkspaceInvitation :execrows
UPDATE access.workspace_invitations
SET revoked_at = $3
WHERE workspace_id = $1 AND id = $2 AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: CreateMemberGroup :one
INSERT INTO access.member_groups (
    id,
    workspace_id,
    name,
    description,
    created_by
) VALUES ($1, $2, $3, $4, $5)
RETURNING id, workspace_id, name, description, created_by, created_at, updated_at;

-- name: GetMemberGroup :one
SELECT
    g.id,
    g.workspace_id,
    g.name,
    g.description,
    g.created_by,
    g.created_at,
    g.updated_at,
    (SELECT COUNT(DISTINCT pra.project_id)::bigint
     FROM access.project_role_assignments pra
     WHERE pra.workspace_id = g.workspace_id AND pra.subject_type = 'group' AND pra.subject_id = g.id) AS assigned_project_count
FROM access.member_groups g
WHERE g.workspace_id = $1 AND g.id = $2;

-- name: ListMemberGroups :many
SELECT
    g.id,
    g.workspace_id,
    g.name,
    g.description,
    g.created_by,
    g.created_at,
    g.updated_at,
    (SELECT COUNT(DISTINCT pra.project_id)::bigint
     FROM access.project_role_assignments pra
     WHERE pra.workspace_id = g.workspace_id AND pra.subject_type = 'group' AND pra.subject_id = g.id) AS assigned_project_count
FROM access.member_groups g
WHERE g.workspace_id = $1
ORDER BY g.created_at ASC, g.id ASC;

-- name: UpdateMemberGroup :one
UPDATE access.member_groups
SET name = $3, description = $4, updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, name, description, created_by, created_at, updated_at;

-- name: DeleteMemberGroup :execrows
DELETE FROM access.member_groups
WHERE workspace_id = $1 AND id = $2;

-- name: ListWorkspaceGroupMemberships :many
SELECT group_id, user_id
FROM access.member_group_members
WHERE workspace_id = $1
ORDER BY group_id ASC, created_at ASC;

-- name: ListUserGroupIDs :many
SELECT group_id
FROM access.member_group_members
WHERE workspace_id = $1 AND user_id = $2
ORDER BY group_id ASC;

-- name: ClearMemberGroupMembers :exec
DELETE FROM access.member_group_members
WHERE workspace_id = $1 AND group_id = $2;

-- name: InsertMemberGroupMember :exec
INSERT INTO access.member_group_members (workspace_id, group_id, user_id, added_by)
VALUES ($1, $2, $3, $4)
ON CONFLICT (workspace_id, group_id, user_id) DO NOTHING;

-- name: DeleteProjectAssignmentsForGroup :exec
DELETE FROM access.project_role_assignments
WHERE workspace_id = $1 AND subject_type = 'group' AND subject_id = $2;

-- name: CreateProjectRoleAssignment :one
INSERT INTO access.project_role_assignments (
    id,
    workspace_id,
    project_id,
    subject_type,
    subject_id,
    role,
    expires_at,
    granted_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, workspace_id, project_id, subject_type, subject_id, role, expires_at, granted_by, created_at;

-- name: ListProjectRoleAssignments :many
SELECT
    pra.id,
    pra.workspace_id,
    pra.project_id,
    pra.subject_type,
    pra.subject_id,
    CASE
        WHEN pra.subject_type = 'user' THEN COALESCE(NULLIF(u.display_name, ''), u.username, pra.subject_id)
        ELSE COALESCE(g.name, pra.subject_id)
    END::text AS subject_label,
    pra.role,
    pra.expires_at,
    pra.granted_by,
    pra.created_at
FROM access.project_role_assignments pra
LEFT JOIN access.users u ON pra.subject_type = 'user' AND u.id = pra.subject_id
LEFT JOIN access.member_groups g ON pra.subject_type = 'group' AND g.workspace_id = pra.workspace_id AND g.id = pra.subject_id
WHERE pra.workspace_id = $1 AND pra.project_id = $2
ORDER BY pra.created_at ASC, pra.id ASC;

-- name: DeleteProjectRoleAssignment :execrows
DELETE FROM access.project_role_assignments
WHERE workspace_id = $1 AND project_id = $2 AND id = $3;

-- name: UpsertProjectPermissionOverride :one
INSERT INTO access.project_permission_overrides (
    id,
    workspace_id,
    project_id,
    user_id,
    permission,
    effect,
    reason,
    expires_at,
    granted_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (workspace_id, project_id, user_id, permission) DO UPDATE
SET
    effect = EXCLUDED.effect,
    reason = EXCLUDED.reason,
    expires_at = EXCLUDED.expires_at,
    granted_by = EXCLUDED.granted_by
RETURNING id, workspace_id, project_id, user_id, permission, effect, reason, expires_at, granted_by, created_at;

-- name: ListProjectPermissionOverrides :many
SELECT
    o.id,
    o.workspace_id,
    o.project_id,
    o.user_id,
    COALESCE(u.username, '')::text AS username,
    COALESCE(u.display_name, '')::text AS display_name,
    o.permission,
    o.effect,
    o.reason,
    o.expires_at,
    o.granted_by,
    o.created_at
FROM access.project_permission_overrides o
LEFT JOIN access.users u ON u.id = o.user_id
WHERE o.workspace_id = $1 AND o.project_id = $2
ORDER BY o.created_at ASC, o.id ASC;

-- name: DeleteProjectPermissionOverride :execrows
DELETE FROM access.project_permission_overrides
WHERE workspace_id = $1 AND project_id = $2 AND id = $3;

-- name: ConvertWorkspaceToTeam :one
UPDATE access.workspaces
SET kind = 'team', name = $2, updated_at = NOW()
WHERE id = $1 AND kind = 'personal'
RETURNING id, slug, name, kind, created_at, updated_at;
