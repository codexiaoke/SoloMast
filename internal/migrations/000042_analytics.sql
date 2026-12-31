-- +goose Up
-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS analytics;

CREATE TABLE analytics.sources (
    id                TEXT PRIMARY KEY,
    workspace_id      TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    project_id        TEXT NOT NULL REFERENCES projects.projects(id) ON DELETE CASCADE,
    enabled           BOOLEAN NOT NULL DEFAULT TRUE,
    ingest_key_hash   TEXT NOT NULL UNIQUE,
    ingest_key_prefix TEXT NOT NULL,
    daily_limit       INTEGER NOT NULL DEFAULT 50000 CHECK (daily_limit >= 100 AND daily_limit <= 5000000),
    retention_days    INTEGER NOT NULL DEFAULT 90 CHECK (retention_days >= 7 AND retention_days <= 365),
    allowed_origins   TEXT[] NOT NULL DEFAULT '{}',
    events_today      INTEGER NOT NULL DEFAULT 0,
    dropped_today     INTEGER NOT NULL DEFAULT 0,
    counter_day       DATE NOT NULL DEFAULT CURRENT_DATE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, project_id)
);

CREATE INDEX idx_analytics_sources_workspace ON analytics.sources (workspace_id, updated_at DESC);

CREATE TABLE analytics.events (
    id              TEXT PRIMARY KEY,
    workspace_id    TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    project_id      TEXT NOT NULL REFERENCES projects.projects(id) ON DELETE CASCADE,
    source_id       TEXT NOT NULL REFERENCES analytics.sources(id) ON DELETE CASCADE,
    event_name      TEXT NOT NULL,
    distinct_hash   TEXT NOT NULL DEFAULT '',
    session_hash    TEXT NOT NULL DEFAULT '',
    release_version TEXT NOT NULL DEFAULT '',
    channel         TEXT NOT NULL DEFAULT 'stable',
    platform        TEXT NOT NULL DEFAULT 'web',
    os_version      TEXT NOT NULL DEFAULT '',
    path            TEXT NOT NULL DEFAULT '',
    props           JSONB NOT NULL DEFAULT '{}'::jsonb,
    occurred_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    received_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_analytics_events_workspace_time ON analytics.events (workspace_id, occurred_at DESC);
CREATE INDEX idx_analytics_events_project_time ON analytics.events (workspace_id, project_id, occurred_at DESC);
CREATE INDEX idx_analytics_events_project_release ON analytics.events (workspace_id, project_id, release_version, occurred_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS analytics.events;
DROP TABLE IF EXISTS analytics.sources;
DROP SCHEMA IF EXISTS analytics;
-- +goose StatementEnd
