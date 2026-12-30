-- +goose Up
CREATE TABLE delivery.repository_grants (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    user_id TEXT NOT NULL REFERENCES access.users(id),
    source_kind TEXT NOT NULL CHECK (source_kind IN ('direct','project')),
    source_id TEXT NOT NULL DEFAULT '',
    role TEXT NOT NULL CHECK (role IN ('','viewer','contributor','developer','maintainer','admin')),
    extra_actions JSONB NOT NULL DEFAULT '[]',
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_by TEXT NOT NULL REFERENCES access.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id)
);

CREATE INDEX repository_grants_by_repository ON delivery.repository_grants
    (workspace_id, repository_id, user_id) WHERE revoked_at IS NULL;
CREATE INDEX repository_grants_by_member ON delivery.repository_grants
    (workspace_id, user_id) WHERE revoked_at IS NULL;

CREATE TABLE delivery.protection_rules (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    pattern TEXT NOT NULL CHECK (char_length(pattern) BETWEEN 1 AND 255),
    deny_force_push BOOLEAN NOT NULL DEFAULT true,
    deny_delete BOOLEAN NOT NULL DEFAULT true,
    require_pull_request BOOLEAN NOT NULL DEFAULT false,
    required_approvals INTEGER NOT NULL DEFAULT 0 CHECK (required_approvals BETWEEN 0 AND 20),
    dismiss_stale_approvals BOOLEAN NOT NULL DEFAULT true,
    disallow_self_approval BOOLEAN NOT NULL DEFAULT true,
    require_conversation_resolution BOOLEAN NOT NULL DEFAULT false,
    require_linear_history BOOLEAN NOT NULL DEFAULT false,
    required_checks JSONB NOT NULL DEFAULT '[]',
    bypass_user_ids JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id),
    UNIQUE (workspace_id, repository_id, pattern)
);

-- +goose Down
DROP TABLE delivery.protection_rules;
DROP TABLE delivery.repository_grants;
