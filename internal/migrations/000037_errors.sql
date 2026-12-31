-- +goose Up
-- Dedicated schema for the application error tracking center (PRD §2.6).
CREATE SCHEMA IF NOT EXISTS errtrack;

CREATE TABLE errtrack.sources (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL REFERENCES projects.projects(id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ingest_key_hash TEXT NOT NULL UNIQUE,
    ingest_key_prefix TEXT NOT NULL,
    daily_limit INTEGER NOT NULL DEFAULT 5000 CHECK (daily_limit >= 100 AND daily_limit <= 500000),
    retention_days INTEGER NOT NULL DEFAULT 30 CHECK (retention_days >= 1 AND retention_days <= 365),
    sample_rate DOUBLE PRECISION NOT NULL DEFAULT 1.0 CHECK (sample_rate > 0 AND sample_rate <= 1.0),
    notify_on_new BOOLEAN NOT NULL DEFAULT TRUE,
    notify_on_regression BOOLEAN NOT NULL DEFAULT TRUE,
    events_today INTEGER NOT NULL DEFAULT 0,
    dropped_today INTEGER NOT NULL DEFAULT 0,
    quota_date DATE NOT NULL DEFAULT CURRENT_DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, project_id)
);

CREATE INDEX idx_errtrack_sources_workspace
    ON errtrack.sources (workspace_id, created_at DESC);

CREATE TABLE errtrack.issues (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL REFERENCES projects.projects(id) ON DELETE CASCADE,
    fingerprint TEXT NOT NULL,
    short_code TEXT NOT NULL,
    exception_type TEXT NOT NULL,
    title TEXT NOT NULL,
    culprit TEXT NOT NULL DEFAULT '',
    level TEXT NOT NULL DEFAULT 'error' CHECK (level IN ('fatal', 'error', 'warning')),
    platform TEXT NOT NULL DEFAULT 'web' CHECK (platform IN ('web', 'backend', 'electron', 'android', 'ios', 'go', 'cli', 'updater', 'other')),
    environment TEXT NOT NULL DEFAULT 'production',
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'in_progress', 'resolved', 'ignored', 'regressed')),
    is_test BOOLEAN NOT NULL DEFAULT FALSE,
    event_count BIGINT NOT NULL DEFAULT 1,
    affected_users_known BOOLEAN NOT NULL DEFAULT FALSE,
    affected_users_count BIGINT NOT NULL DEFAULT 0,
    first_release TEXT NOT NULL DEFAULT '',
    last_release TEXT NOT NULL DEFAULT '',
    resolved_release TEXT NOT NULL DEFAULT '',
    linked_work_item_id TEXT REFERENCES projects.work_items(id) ON DELETE SET NULL,
    linked_commit TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, project_id, fingerprint, is_test)
);

CREATE INDEX idx_errtrack_issues_ws_last_seen
    ON errtrack.issues (workspace_id, last_seen_at DESC, id DESC);

CREATE INDEX idx_errtrack_issues_ws_project_status
    ON errtrack.issues (workspace_id, project_id, status, last_seen_at DESC);

CREATE TABLE errtrack.events (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL REFERENCES projects.projects(id) ON DELETE CASCADE,
    issue_id TEXT NOT NULL REFERENCES errtrack.issues(id) ON DELETE CASCADE,
    client_event_id TEXT NOT NULL DEFAULT '',
    exception_type TEXT NOT NULL,
    message TEXT NOT NULL,
    stack_trace TEXT NOT NULL DEFAULT '',
    level TEXT NOT NULL DEFAULT 'error' CHECK (level IN ('fatal', 'error', 'warning')),
    platform TEXT NOT NULL DEFAULT 'web',
    environment TEXT NOT NULL DEFAULT 'production',
    release_version TEXT NOT NULL DEFAULT '',
    channel TEXT NOT NULL DEFAULT '',
    user_hash TEXT NOT NULL DEFAULT '',
    tags JSONB NOT NULL DEFAULT '{}'::jsonb,
    context JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_test BOOLEAN NOT NULL DEFAULT FALSE,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_errtrack_events_dedup
    ON errtrack.events (workspace_id, project_id, client_event_id)
    WHERE client_event_id <> '';

CREATE INDEX idx_errtrack_events_issue_occurred
    ON errtrack.events (workspace_id, issue_id, occurred_at DESC, id DESC);

CREATE INDEX idx_errtrack_events_ws_received
    ON errtrack.events (workspace_id, received_at DESC);

-- +goose Down
DROP TABLE IF EXISTS errtrack.events;
DROP TABLE IF EXISTS errtrack.issues;
DROP TABLE IF EXISTS errtrack.sources;
DROP SCHEMA IF EXISTS errtrack;
