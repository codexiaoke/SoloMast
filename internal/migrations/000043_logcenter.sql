-- +goose Up
-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS logcenter;

CREATE TABLE logcenter.sources (
    id                TEXT PRIMARY KEY,
    workspace_id      TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    project_id        TEXT NOT NULL REFERENCES projects.projects(id) ON DELETE CASCADE,
    enabled           BOOLEAN NOT NULL DEFAULT TRUE,
    ingest_key_hash   TEXT NOT NULL UNIQUE,
    ingest_key_prefix TEXT NOT NULL,
    daily_limit       INTEGER NOT NULL DEFAULT 100000 CHECK (daily_limit >= 100 AND daily_limit <= 5000000),
    retention_days    INTEGER NOT NULL DEFAULT 30 CHECK (retention_days >= 1 AND retention_days <= 365),
    events_today      INTEGER NOT NULL DEFAULT 0,
    dropped_today     INTEGER NOT NULL DEFAULT 0,
    counter_day       DATE NOT NULL DEFAULT CURRENT_DATE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, project_id)
);

CREATE INDEX idx_logcenter_sources_workspace ON logcenter.sources (workspace_id, updated_at DESC);

CREATE TABLE logcenter.entries (
    id              TEXT PRIMARY KEY,
    workspace_id    TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    project_id      TEXT NOT NULL REFERENCES projects.projects(id) ON DELETE CASCADE,
    source_id       TEXT NOT NULL REFERENCES logcenter.sources(id) ON DELETE CASCADE,
    environment     TEXT NOT NULL DEFAULT 'production',
    service         TEXT NOT NULL DEFAULT 'app',
    level           TEXT NOT NULL DEFAULT 'info' CHECK (level IN ('debug', 'info', 'warn', 'error', 'fatal')),
    message         TEXT NOT NULL,
    trace_id        TEXT NOT NULL DEFAULT '',
    release_version TEXT NOT NULL DEFAULT '',
    attrs           JSONB NOT NULL DEFAULT '{}'::jsonb,
    redacted        BOOLEAN NOT NULL DEFAULT FALSE,
    occurred_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    received_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_logcenter_entries_workspace_time ON logcenter.entries (workspace_id, occurred_at DESC);
CREATE INDEX idx_logcenter_entries_proj_level_time ON logcenter.entries (workspace_id, project_id, level, occurred_at DESC);
CREATE INDEX idx_logcenter_entries_trace ON logcenter.entries (workspace_id, trace_id) WHERE trace_id <> '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS logcenter.entries;
DROP TABLE IF EXISTS logcenter.sources;
DROP SCHEMA IF EXISTS logcenter;
-- +goose StatementEnd
