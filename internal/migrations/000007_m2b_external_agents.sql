-- +goose Up
-- M2-B schema: external coding agent identities (hashed tokens only), per-project
-- least-privilege permission grants, and progress/handover check-in reports.

CREATE TABLE external_agents (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'external_mcp'
        CHECK (kind IN ('external_mcp', 'external_cli')),
    client_type TEXT NOT NULL DEFAULT 'custom'
        CHECK (client_type IN ('claude_code', 'codex', 'cursor', 'custom')),
    device_label TEXT NOT NULL DEFAULT '',
    permission_mode TEXT NOT NULL DEFAULT 'read_only'
        CHECK (permission_mode IN ('read_only', 'develop', 'ops')),
    all_projects BOOLEAN NOT NULL DEFAULT FALSE,
    token_hash TEXT NOT NULL UNIQUE,
    token_hint TEXT NOT NULL,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    last_seen_at TIMESTAMPTZ,
    created_by TEXT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id)
);

CREATE INDEX idx_external_agents_workspace_list
    ON external_agents (workspace_id, revoked_at NULLS FIRST, updated_at DESC, id DESC);

CREATE TABLE agent_project_grants (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    agent_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    permission_mode TEXT NOT NULL DEFAULT 'read_only'
        CHECK (permission_mode IN ('read_only', 'develop', 'ops')),
    expires_at TIMESTAMPTZ,
    created_by TEXT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, agent_id, project_id),
    FOREIGN KEY (workspace_id, agent_id) REFERENCES external_agents (workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX idx_agent_project_grants_project
    ON agent_project_grants (workspace_id, project_id, updated_at DESC);

CREATE TABLE agent_reports (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    agent_id TEXT NOT NULL,
    project_id TEXT,
    status TEXT NOT NULL DEFAULT 'working'
        CHECK (status IN ('working', 'blocked', 'handoff', 'completed')),
    summary TEXT NOT NULL,
    handover_note TEXT NOT NULL DEFAULT '',
    branch TEXT NOT NULL DEFAULT '',
    sync_state TEXT NOT NULL DEFAULT 'unknown'
        CHECK (sync_state IN ('clean', 'dirty', 'ahead', 'behind', 'unknown')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, agent_id) REFERENCES external_agents (workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects (workspace_id, id) ON DELETE SET NULL
);

CREATE INDEX idx_agent_reports_agent_created
    ON agent_reports (workspace_id, agent_id, created_at DESC, id DESC);

CREATE INDEX idx_agent_reports_project_created
    ON agent_reports (workspace_id, project_id, created_at DESC, id DESC)
    WHERE project_id IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS agent_reports;
DROP TABLE IF EXISTS agent_project_grants;
DROP TABLE IF EXISTS external_agents;
