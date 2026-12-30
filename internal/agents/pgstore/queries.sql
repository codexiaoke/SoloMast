-- External agents domain SQL queries (strictly scoped by workspace_id = $1).

-- name: CreateExternalAgent :one
INSERT INTO agents.external_agents (
    id,
    workspace_id,
    name,
    kind,
    client_type,
    device_label,
    permission_mode,
    all_projects,
    token_hash,
    token_hint,
    expires_at,
    created_by
) VALUES ($2, $1, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING id, workspace_id, name, kind, client_type, device_label, permission_mode, all_projects, token_hash, token_hint, expires_at, revoked_at, last_seen_at, created_by, created_at, updated_at;

-- name: GetExternalAgent :one
SELECT id, workspace_id, name, kind, client_type, device_label, permission_mode, all_projects, token_hash, token_hint, expires_at, revoked_at, last_seen_at, created_by, created_at, updated_at
FROM agents.external_agents
WHERE workspace_id = $1 AND id = $2;

-- name: GetExternalAgentByTokenHash :one
SELECT id, workspace_id, name, kind, client_type, device_label, permission_mode, all_projects, token_hash, token_hint, expires_at, revoked_at, last_seen_at, created_by, created_at, updated_at
FROM agents.external_agents
WHERE token_hash = $1;

-- name: ListExternalAgents :many
SELECT id, workspace_id, name, kind, client_type, device_label, permission_mode, all_projects, token_hash, token_hint, expires_at, revoked_at, last_seen_at, created_by, created_at, updated_at
FROM agents.external_agents
WHERE workspace_id = $1
ORDER BY revoked_at NULLS FIRST, updated_at DESC, id DESC;

-- name: RevokeExternalAgent :one
UPDATE agents.external_agents
SET revoked_at = NOW(), updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, name, kind, client_type, device_label, permission_mode, all_projects, token_hash, token_hint, expires_at, revoked_at, last_seen_at, created_by, created_at, updated_at;

-- name: RestoreExternalAgent :one
UPDATE agents.external_agents
SET revoked_at = NULL, updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, name, kind, client_type, device_label, permission_mode, all_projects, token_hash, token_hint, expires_at, revoked_at, last_seen_at, created_by, created_at, updated_at;

-- name: RotateExternalAgentToken :one
UPDATE agents.external_agents
SET token_hash = $3, token_hint = $4, revoked_at = NULL, updated_at = NOW()
WHERE workspace_id = $1 AND id = $2
RETURNING id, workspace_id, name, kind, client_type, device_label, permission_mode, all_projects, token_hash, token_hint, expires_at, revoked_at, last_seen_at, created_by, created_at, updated_at;

-- name: TouchExternalAgentLastSeen :exec
UPDATE agents.external_agents
SET last_seen_at = NOW()
WHERE workspace_id = $1 AND id = $2;

-- name: DeleteExternalAgent :execrows
DELETE FROM agents.external_agents
WHERE workspace_id = $1 AND id = $2;

-- name: UpsertAgentProjectGrant :one
INSERT INTO agents.agent_project_grants (
    id,
    workspace_id,
    agent_id,
    project_id,
    permission_mode,
    expires_at,
    created_by
) VALUES ($2, $1, $3, $4, $5, $6, $7)
ON CONFLICT (workspace_id, agent_id, project_id)
DO UPDATE SET
    permission_mode = EXCLUDED.permission_mode,
    expires_at = EXCLUDED.expires_at,
    updated_at = NOW()
RETURNING id, workspace_id, agent_id, project_id, permission_mode, expires_at, created_by, created_at, updated_at;

-- name: ListWorkspaceAgentGrants :many
SELECT id, workspace_id, agent_id, project_id, permission_mode, expires_at, created_by, created_at, updated_at
FROM agents.agent_project_grants
WHERE workspace_id = $1
ORDER BY created_at ASC, id ASC;

-- name: ListAgentGrantsByAgent :many
SELECT id, workspace_id, agent_id, project_id, permission_mode, expires_at, created_by, created_at, updated_at
FROM agents.agent_project_grants
WHERE workspace_id = $1 AND agent_id = $2
ORDER BY created_at ASC, id ASC;

-- name: DeleteAgentProjectGrant :execrows
DELETE FROM agents.agent_project_grants
WHERE workspace_id = $1 AND agent_id = $2 AND project_id = $3;

-- name: CreateAgentReport :one
INSERT INTO agents.agent_reports (
    id,
    workspace_id,
    agent_id,
    project_id,
    status,
    summary,
    handover_note,
    branch,
    sync_state
) VALUES ($2, $1, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, workspace_id, agent_id, project_id, status, summary, handover_note, branch, sync_state, created_at;

-- name: ListAgentReportsByAgent :many
SELECT id, workspace_id, agent_id, project_id, status, summary, handover_note, branch, sync_state, created_at
FROM agents.agent_reports
WHERE workspace_id = $1 AND agent_id = $2
ORDER BY created_at DESC, id DESC
LIMIT 50;

-- name: ListLatestReportsPerWorkspace :many
SELECT DISTINCT ON (agent_id)
    id, workspace_id, agent_id, project_id, status, summary, handover_note, branch, sync_state, created_at
FROM agents.agent_reports
WHERE workspace_id = $1
ORDER BY agent_id, created_at DESC, id DESC;
