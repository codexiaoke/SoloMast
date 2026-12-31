-- Keep immutable versions separate from pending reviews and per-consumer receipts.
-- +goose Up
CREATE SCHEMA configs;
CREATE TABLE configs.changes (
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    id TEXT PRIMARY KEY, project_id TEXT,
    environment TEXT NOT NULL, service_id TEXT NOT NULL, name TEXT NOT NULL,
    revision INTEGER NOT NULL CHECK (revision > 0),
    state TEXT NOT NULL CHECK (state IN ('pending','published','rejected')),
    format TEXT NOT NULL, content TEXT NOT NULL, removed BOOLEAN NOT NULL,
    author TEXT NOT NULL, reviewer TEXT NOT NULL DEFAULT '', created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id,project_id) REFERENCES projects.projects(workspace_id,id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX config_versions ON configs.changes
    (workspace_id,project_id,environment,service_id,name,revision DESC) NULLS NOT DISTINCT WHERE state='published';
CREATE INDEX config_reviews ON configs.changes(workspace_id,project_id) WHERE state='pending';
CREATE TABLE configs.clients (
    workspace_id TEXT NOT NULL, id TEXT PRIMARY KEY, project_id TEXT NOT NULL,
    environment TEXT NOT NULL, service_id TEXT NOT NULL, service TEXT NOT NULL,
    label TEXT NOT NULL, token_hash TEXT NOT NULL UNIQUE, expires_at TIMESTAMPTZ NOT NULL,
    last_seen TIMESTAMPTZ, applied TEXT NOT NULL DEFAULT '', applied_at TIMESTAMPTZ,
    reported TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT '', reported_at TIMESTAMPTZ,
    FOREIGN KEY (workspace_id,project_id,service_id) REFERENCES projects.environment_services(workspace_id,project_id,id) ON DELETE CASCADE
);
CREATE INDEX config_clients ON configs.clients(workspace_id,project_id,service_id);
-- +goose Down
DROP TABLE configs.clients;
DROP TABLE configs.changes;
DROP SCHEMA configs;
