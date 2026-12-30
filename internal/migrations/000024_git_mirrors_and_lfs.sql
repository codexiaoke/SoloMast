-- +goose Up
CREATE TABLE delivery.repository_mirrors (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    direction TEXT NOT NULL CHECK (direction IN ('pull','push')),
    remote_url TEXT NOT NULL,
    canonical_key TEXT NOT NULL,
    secret_id TEXT,
    requires_secret BOOLEAN NOT NULL DEFAULT false,
    auth_username TEXT NOT NULL DEFAULT '',
    ssh_known_host TEXT NOT NULL DEFAULT '',
    ssh_host_fingerprint TEXT NOT NULL DEFAULT '',
    allowed_branches JSONB NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(allowed_branches) = 'array'),
    allowed_tags JSONB NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(allowed_tags) = 'array'),
    enabled BOOLEAN NOT NULL DEFAULT true,
    sync_interval_minutes INTEGER NOT NULL DEFAULT 0 CHECK (sync_interval_minutes = 0 OR sync_interval_minutes BETWEEN 5 AND 10080),
    confirm_external_publish BOOLEAN NOT NULL DEFAULT false,
    status TEXT NOT NULL DEFAULT 'idle' CHECK (status IN ('idle','queued','syncing','paused','failed')),
    active_operation_id TEXT NOT NULL DEFAULT '',
    -- Superseded timers must not run after a configuration change or manual sync.
    scheduled_operation_id TEXT NOT NULL DEFAULT '',
    operation_actor TEXT REFERENCES access.users(id),
    approved_force_refs JSONB NOT NULL DEFAULT '{}',
    last_baseline JSONB NOT NULL DEFAULT '{}',
    last_result JSONB,
    last_error_code TEXT NOT NULL DEFAULT '',
    last_error_message TEXT NOT NULL DEFAULT '',
    last_synced_at TIMESTAMPTZ,
    next_sync_at TIMESTAMPTZ,
    created_by TEXT NOT NULL REFERENCES access.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (direction <> 'push' OR confirm_external_publish),
    CHECK (secret_id IS NULL OR requires_secret),
    CHECK ((status IN ('queued','syncing')) = (active_operation_id <> '')),
    CHECK ((scheduled_operation_id <> '') = (next_sync_at IS NOT NULL)),
    UNIQUE (workspace_id, repository_id, id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id),
    FOREIGN KEY (workspace_id, secret_id) REFERENCES access.secrets(workspace_id, id) ON DELETE SET NULL (secret_id)
);

CREATE UNIQUE INDEX repository_mirrors_single_pull ON delivery.repository_mirrors (workspace_id, repository_id)
    WHERE direction = 'pull' AND enabled = true;

-- +goose Down
DROP TABLE delivery.repository_mirrors;
