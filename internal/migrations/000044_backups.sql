-- +goose Up
-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS backups;

CREATE TABLE backups.snapshots (
    id                TEXT PRIMARY KEY,
    workspace_id      TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    scope             TEXT NOT NULL CHECK (scope IN ('workspace', 'project')),
    project_id        TEXT REFERENCES projects.projects(id) ON DELETE SET NULL,
    label             TEXT NOT NULL DEFAULT '',
    included_sections TEXT[] NOT NULL DEFAULT '{}',
    status            TEXT NOT NULL DEFAULT 'ready' CHECK (status IN ('ready', 'verified', 'corrupted')),
    size_bytes        BIGINT NOT NULL DEFAULT 0,
    sha256            TEXT NOT NULL,
    storage_rel_path  TEXT NOT NULL,
    manifest          JSONB NOT NULL DEFAULT '{}'::jsonb,
    verified_at       TIMESTAMPTZ,
    created_by        TEXT NOT NULL REFERENCES access.users(id),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_backups_snapshots_workspace ON backups.snapshots (workspace_id, created_at DESC);

CREATE TABLE backups.schedules (
    id                TEXT PRIMARY KEY,
    workspace_id      TEXT NOT NULL UNIQUE REFERENCES access.workspaces(id) ON DELETE CASCADE,
    enabled           BOOLEAN NOT NULL DEFAULT FALSE,
    interval_hours    INTEGER NOT NULL DEFAULT 24 CHECK (interval_hours >= 1 AND interval_hours <= 720),
    retention_count   INTEGER NOT NULL DEFAULT 14 CHECK (retention_count >= 1 AND retention_count <= 365),
    included_sections TEXT[] NOT NULL DEFAULT ARRAY['projects', 'work_items', 'documents', 'ideas', 'feedback']::text[],
    last_run_at       TIMESTAMPTZ,
    next_run_at       TIMESTAMPTZ,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS backups.schedules;
DROP TABLE IF EXISTS backups.snapshots;
DROP SCHEMA IF EXISTS backups;
-- +goose StatementEnd
