-- +goose Up
-- Application distribution, multi-platform release artifacts, rollout policies,
-- and public auto-update check service (PRD §5.10).

CREATE SCHEMA IF NOT EXISTS artifacts;

CREATE TABLE artifacts.apps (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    public_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    default_channel TEXT NOT NULL DEFAULT 'stable'
        CHECK (default_channel IN ('stable', 'beta', 'alpha', 'nightly')),
    min_version TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL REFERENCES access.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects.projects (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX idx_artifacts_apps_workspace
    ON artifacts.apps (workspace_id, updated_at DESC, id DESC);

CREATE TABLE artifacts.releases (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    app_id TEXT NOT NULL,
    version TEXT NOT NULL,
    channel TEXT NOT NULL DEFAULT 'stable'
        CHECK (channel IN ('stable', 'beta', 'alpha', 'nightly')),
    status TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'published', 'paused', 'yanked')),
    rollout_percent INTEGER NOT NULL DEFAULT 100
        CHECK (rollout_percent >= 0 AND rollout_percent <= 100),
    mandatory BOOLEAN NOT NULL DEFAULT FALSE,
    min_supported_version TEXT NOT NULL DEFAULT '',
    release_notes TEXT NOT NULL DEFAULT '',
    pause_reason TEXT NOT NULL DEFAULT '',
    published_at TIMESTAMPTZ,
    created_by TEXT NOT NULL REFERENCES access.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, app_id, channel, version),
    FOREIGN KEY (workspace_id, app_id) REFERENCES artifacts.apps (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX idx_artifacts_releases_app
    ON artifacts.releases (workspace_id, app_id, created_at DESC, id DESC);

CREATE TABLE artifacts.files (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    app_id TEXT NOT NULL,
    release_id TEXT NOT NULL,
    filename TEXT NOT NULL,
    platform TEXT NOT NULL CHECK (platform IN ('macos', 'windows', 'linux', 'android', 'ios', 'universal')),
    arch TEXT NOT NULL CHECK (arch IN ('arm64', 'amd64', 'universal')),
    content_type TEXT NOT NULL DEFAULT 'application/octet-stream',
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    sha256 TEXT NOT NULL,
    storage_rel_path TEXT NOT NULL,
    download_count BIGINT NOT NULL DEFAULT 0,
    created_by TEXT NOT NULL REFERENCES access.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, release_id, filename),
    FOREIGN KEY (workspace_id, release_id) REFERENCES artifacts.releases (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX idx_artifacts_files_release
    ON artifacts.files (workspace_id, release_id, created_at ASC);

-- +goose Down
DROP TABLE IF EXISTS artifacts.files;
DROP TABLE IF EXISTS artifacts.releases;
DROP TABLE IF EXISTS artifacts.apps;
DROP SCHEMA IF EXISTS artifacts;
