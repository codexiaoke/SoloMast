-- +goose Up
-- M1-A core schema: local authentication, TOTP, sessions, workspace membership,
-- idea pool, idempotent project conversion, unified operation timeline, audit logs,
-- and singleton system bootstrap settings.

CREATE TABLE users (
    id TEXT PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('super_admin', 'member', 'temporary')),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Enforce case-insensitive username uniqueness to prevent look-alike accounts.
CREATE UNIQUE INDEX idx_users_username_lower ON users (LOWER(username));

CREATE TABLE user_totp (
    user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    secret_ciphertext TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    recovery_codes_hash TEXT[] NOT NULL DEFAULT '{}',
    last_used_step BIGINT,
    confirmed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE user_sessions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    user_agent TEXT NOT NULL DEFAULT '',
    ip_addr TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_user_sessions_user_active
    ON user_sessions (user_id, created_at DESC)
    WHERE revoked_at IS NULL;

-- Short-lived single-use challenges for two-step TOTP login verification.
CREATE TABLE auth_challenges (
    token_hash TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose TEXT NOT NULL CHECK (purpose IN ('totp_login')),
    ip_addr TEXT NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT '',
    attempts INTEGER NOT NULL DEFAULT 0,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_auth_challenges_user_expires
    ON auth_challenges (user_id, expires_at DESC);

-- Singleton settings row enforced by CHECK (id = 1) so concurrent bootstrap
-- requests atomically race on the primary key and at most one succeeds.
CREATE TABLE system_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    admin_entry_path TEXT NOT NULL,
    bootstrapped_at TIMESTAMPTZ,
    bootstrapped_by TEXT REFERENCES users(id),
    default_workspace_id TEXT REFERENCES workspaces(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE workspace_members (
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('owner', 'admin', 'member')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (workspace_id, user_id)
);

CREATE INDEX idx_workspace_members_user
    ON workspace_members (user_id, created_at ASC);

CREATE TABLE ideas (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    category TEXT NOT NULL DEFAULT '',
    tags TEXT[] NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'shelved', 'archived', 'converted')),
    starred BOOLEAN NOT NULL DEFAULT FALSE,
    pinned BOOLEAN NOT NULL DEFAULT FALSE,
    project_id TEXT,
    created_by TEXT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id)
);

CREATE INDEX idx_ideas_workspace_list
    ON ideas (workspace_id, pinned DESC, updated_at DESC, id DESC);
CREATE INDEX idx_ideas_workspace_status
    ON ideas (workspace_id, status, updated_at DESC);
CREATE INDEX idx_ideas_tags_gin
    ON ideas USING GIN (tags);

CREATE TABLE projects (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    slug TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    stage TEXT NOT NULL DEFAULT 'discovery'
        CHECK (stage IN ('discovery', 'planning', 'building', 'testing', 'launched', 'paused', 'archived')),
    visibility TEXT NOT NULL DEFAULT 'private'
        CHECK (visibility IN ('private', 'team', 'members')),
    repo_url TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    source_idea_id TEXT,
    created_by TEXT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, slug),
    FOREIGN KEY (workspace_id, source_idea_id) REFERENCES ideas (workspace_id, id)
);

-- Guarantee at most one project is created from a given idea within the same workspace.
CREATE UNIQUE INDEX idx_projects_workspace_source_idea
    ON projects (workspace_id, source_idea_id)
    WHERE source_idea_id IS NOT NULL;

CREATE INDEX idx_projects_workspace_stage
    ON projects (workspace_id, stage, updated_at DESC, id DESC);

-- Composite FK ensures an idea can only link to a project inside the same workspace.
ALTER TABLE ideas
    ADD CONSTRAINT fk_ideas_project
    FOREIGN KEY (workspace_id, project_id)
    REFERENCES projects (workspace_id, id);

CREATE TABLE timeline_events (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    operation_id TEXT,
    event_type TEXT NOT NULL,
    actor_id TEXT,
    project_id TEXT,
    resource_type TEXT NOT NULL,
    resource_id TEXT NOT NULL,
    summary TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_timeline_events_workspace_occurred
    ON timeline_events (workspace_id, occurred_at DESC, id DESC);
CREATE INDEX idx_timeline_events_workspace_project
    ON timeline_events (workspace_id, project_id, occurred_at DESC, id DESC)
    WHERE project_id IS NOT NULL;
CREATE INDEX idx_timeline_events_workspace_operation
    ON timeline_events (workspace_id, operation_id, occurred_at DESC, id DESC)
    WHERE operation_id IS NOT NULL;
CREATE INDEX idx_timeline_events_workspace_type
    ON timeline_events (workspace_id, event_type, occurred_at DESC, id DESC);

-- Audit logs allow NULL workspace_id for panel-wide auth events (bootstrap, login, logout).
CREATE TABLE audit_logs (
    id TEXT PRIMARY KEY,
    workspace_id TEXT REFERENCES workspaces(id) ON DELETE SET NULL,
    operation_id TEXT,
    actor_id TEXT,
    action TEXT NOT NULL,
    target_type TEXT NOT NULL,
    target_id TEXT NOT NULL,
    result TEXT NOT NULL CHECK (result IN ('success', 'denied', 'failed')),
    ip_addr TEXT NOT NULL DEFAULT '',
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_workspace_created
    ON audit_logs (workspace_id, created_at DESC, id DESC)
    WHERE workspace_id IS NOT NULL;
CREATE INDEX idx_audit_logs_actor_created
    ON audit_logs (actor_id, created_at DESC, id DESC)
    WHERE actor_id IS NOT NULL;
CREATE INDEX idx_audit_logs_operation
    ON audit_logs (operation_id)
    WHERE operation_id IS NOT NULL;

-- +goose Down
ALTER TABLE IF EXISTS ideas DROP CONSTRAINT IF EXISTS fk_ideas_project;
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS timeline_events;
DROP TABLE IF EXISTS projects;
DROP TABLE IF EXISTS ideas;
DROP TABLE IF EXISTS workspace_members;
DROP TABLE IF EXISTS system_settings;
DROP TABLE IF EXISTS auth_challenges;
DROP TABLE IF EXISTS user_sessions;
DROP TABLE IF EXISTS user_totp;
DROP TABLE IF EXISTS users;
