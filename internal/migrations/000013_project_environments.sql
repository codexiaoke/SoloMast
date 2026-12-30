-- +goose Up
CREATE TABLE projects.environment_services (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    revision INTEGER NOT NULL CHECK (revision > 0),
    environment TEXT NOT NULL,
    service TEXT NOT NULL,
    device TEXT NOT NULL,
    url TEXT NOT NULL,
    port INTEGER NOT NULL CHECK (port BETWEEN 0 AND 65535),
    method TEXT NOT NULL,
    repository TEXT NOT NULL,
    branch TEXT NOT NULL,
    current_version TEXT NOT NULL,
    git_commit TEXT NOT NULL,
    health TEXT NOT NULL CHECK (health IN ('unknown','healthy','degraded','unavailable')),
    checked_at TIMESTAMPTZ,
    checked_by TEXT NOT NULL,
    last_action TEXT NOT NULL,
    last_result TEXT NOT NULL,
    last_target TEXT NOT NULL,
    last_attempt_at TIMESTAMPTZ,
    agent_id TEXT NOT NULL,
    agent_name TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((health = 'unknown') = (checked_at IS NULL)),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects.projects(workspace_id, id) ON DELETE CASCADE,
    UNIQUE (workspace_id, project_id, id),
    UNIQUE (workspace_id, project_id, environment, service)
);

CREATE TABLE projects.deployments (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    service_id TEXT NOT NULL,
    revision INTEGER NOT NULL,
    action TEXT NOT NULL CHECK (action IN ('deploy','rollback')),
    result TEXT NOT NULL CHECK (result IN ('succeeded','failed')),
    source TEXT NOT NULL CHECK (source IN ('agent','solomast')),
    occurred_at TIMESTAMPTZ NOT NULL,
    from_version TEXT NOT NULL,
    target_version TEXT NOT NULL,
    git_commit TEXT NOT NULL,
    notes TEXT NOT NULL,
    failure_reason TEXT NOT NULL,
    agent_id TEXT NOT NULL,
    agent_name TEXT NOT NULL,
    snapshot JSONB NOT NULL,
    FOREIGN KEY (workspace_id, project_id, service_id) REFERENCES projects.environment_services(workspace_id, project_id, id) ON DELETE CASCADE,
    UNIQUE (workspace_id, project_id, service_id, revision)
);
CREATE INDEX deployments_recent ON projects.deployments (workspace_id, project_id, occurred_at DESC, id DESC);
CREATE INDEX deployments_by_service ON projects.deployments (workspace_id, project_id, service_id, occurred_at DESC, id DESC);

-- +goose Down
DROP TABLE projects.deployments;
DROP TABLE projects.environment_services;
