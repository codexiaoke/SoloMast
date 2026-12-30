-- +goose Up
CREATE SCHEMA IF NOT EXISTS delivery;

-- The hosting role must not need access to password hashes or panel sessions.
CREATE VIEW access.git_principals AS
SELECT m.workspace_id, m.user_id
FROM access.workspace_members AS m
JOIN access.users AS u ON u.id = m.user_id
WHERE u.is_active;

CREATE TABLE delivery.repositories (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id),
    owner_id TEXT NOT NULL REFERENCES access.users(id),
    name TEXT NOT NULL CHECK (name ~ '^[a-z0-9][a-z0-9._-]{0,62}$'),
    default_branch TEXT NOT NULL,
    visibility TEXT NOT NULL DEFAULT 'private' CHECK (visibility IN ('private','public')),
    state TEXT NOT NULL DEFAULT 'provisioning' CHECK (state IN ('provisioning','ready')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, name)
);

CREATE TABLE delivery.repository_credentials (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    user_id TEXT NOT NULL REFERENCES access.users(id),
    kind TEXT NOT NULL CHECK (kind IN ('token','ssh')),
    fingerprint TEXT NOT NULL,
    writable BOOLEAN NOT NULL DEFAULT false,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id)
);

CREATE INDEX repository_credentials_lookup ON delivery.repository_credentials
    (workspace_id, repository_id, kind, fingerprint) WHERE revoked_at IS NULL;

CREATE TABLE delivery.git_pushes (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    credential_id TEXT NOT NULL,
    actor_id TEXT NOT NULL REFERENCES access.users(id),
    protocol TEXT NOT NULL,
    changes JSONB NOT NULL,
    applied JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ,
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id)
);

-- A writer must reconcile a missing receipt before admitting a new push.
CREATE UNIQUE INDEX git_pending_push ON delivery.git_pushes (workspace_id, repository_id)
    WHERE finished_at IS NULL;

-- +goose Down
DROP TABLE delivery.git_pushes;
DROP TABLE delivery.repository_credentials;
DROP TABLE delivery.repositories;
DROP VIEW access.git_principals;
