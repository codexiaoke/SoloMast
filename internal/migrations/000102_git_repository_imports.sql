-- +goose Up
CREATE TABLE delivery.repository_imports (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id),
    owner_id TEXT NOT NULL REFERENCES access.users(id),
    repository_id TEXT,
    operation_id TEXT NOT NULL UNIQUE,
    task_id TEXT,
    target_name TEXT NOT NULL CHECK (target_name ~ '^[a-z0-9][a-z0-9._-]{0,62}$'),
    default_branch TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '' CHECK (char_length(description) <= 1000),
    source_url TEXT NOT NULL,
    canonical_key TEXT NOT NULL,
    secret_id TEXT,
    -- Deleting a vault entry must never turn an authenticated retry into anonymous access.
    requires_secret BOOLEAN NOT NULL DEFAULT false,
    auth_username TEXT NOT NULL DEFAULT '',
    ssh_known_host TEXT NOT NULL DEFAULT '',
    ssh_host_fingerprint TEXT NOT NULL DEFAULT '',
    selected_branches JSONB NOT NULL DEFAULT '[]',
    selected_tags JSONB NOT NULL DEFAULT '[]',
    preview_snapshot JSONB,
    status TEXT NOT NULL CHECK (status IN ('queued','running','partial','succeeded','failed','canceled')),
    verification JSONB,
    error_code TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ,
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, repository_id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id),
    FOREIGN KEY (workspace_id, task_id) REFERENCES system.background_tasks(workspace_id, id),
    FOREIGN KEY (workspace_id, secret_id) REFERENCES access.secrets(workspace_id, id) ON DELETE SET NULL (secret_id)
);

CREATE INDEX repository_imports_owner ON delivery.repository_imports (workspace_id, owner_id, created_at DESC);

-- +goose Down
DROP TABLE delivery.repository_imports;
