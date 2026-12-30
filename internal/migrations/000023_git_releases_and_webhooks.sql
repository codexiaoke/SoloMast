-- +goose Up
CREATE TABLE delivery.releases (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    tag_name TEXT NOT NULL CHECK (char_length(tag_name) BETWEEN 1 AND 255),
    tag_oid TEXT NOT NULL,
    commit_oid TEXT NOT NULL,
    title TEXT NOT NULL CHECK (char_length(title) BETWEEN 1 AND 255),
    body TEXT NOT NULL DEFAULT '' CHECK (char_length(body) <= 50000),
    draft BOOLEAN NOT NULL DEFAULT true,
    prerelease BOOLEAN NOT NULL DEFAULT false,
    created_by TEXT NOT NULL REFERENCES access.users(id),
    published_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (draft = (published_at IS NULL)),
    UNIQUE (workspace_id, repository_id, id),
    UNIQUE (workspace_id, repository_id, tag_name),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id)
);

CREATE TABLE delivery.release_attachments (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    release_id TEXT NOT NULL,
    filename TEXT NOT NULL CHECK (char_length(filename) BETWEEN 1 AND 255),
    content_type TEXT NOT NULL DEFAULT 'application/octet-stream',
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    sha256 TEXT NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    is_public BOOLEAN NOT NULL DEFAULT false,
    uploaded_by TEXT NOT NULL REFERENCES access.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, repository_id, release_id, filename),
    FOREIGN KEY (workspace_id, repository_id, release_id) REFERENCES delivery.releases(workspace_id, repository_id, id) ON DELETE CASCADE
);

CREATE TABLE delivery.webhooks (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    target_url TEXT NOT NULL,
    secret_id TEXT,
    requires_secret BOOLEAN NOT NULL DEFAULT false,
    events JSONB NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(events) = 'array' AND events <@ '["push","pull_request","release"]'),
    active BOOLEAN NOT NULL DEFAULT true,
    created_by TEXT NOT NULL REFERENCES access.users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (secret_id IS NULL OR requires_secret),
    UNIQUE (workspace_id, repository_id, id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id),
    FOREIGN KEY (workspace_id, secret_id) REFERENCES access.secrets(workspace_id, id) ON DELETE SET NULL (secret_id)
);

CREATE TABLE delivery.webhook_deliveries (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    webhook_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    event_type TEXT NOT NULL CHECK (event_type IN ('push','pull_request','release','ping')),
    payload JSONB NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('queued','succeeded','failed')),
    -- A manual retry supersedes any scheduled attempts of the previous River job.
    job_id BIGINT NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    last_status_code INTEGER NOT NULL DEFAULT 0,
    last_response_summary TEXT NOT NULL DEFAULT '',
    last_error TEXT NOT NULL DEFAULT '',
    duration_ms INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    delivered_at TIMESTAMPTZ,
    UNIQUE (workspace_id, webhook_id, event_id),
    UNIQUE (workspace_id, repository_id, id),
    FOREIGN KEY (workspace_id, repository_id, webhook_id) REFERENCES delivery.webhooks(workspace_id, repository_id, id) ON DELETE CASCADE
);

CREATE INDEX webhook_delivery_history ON delivery.webhook_deliveries (workspace_id, repository_id, webhook_id, id DESC);

CREATE TABLE delivery.webhook_attempts (
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    delivery_id TEXT NOT NULL,
    attempt INTEGER NOT NULL,
    status_code INTEGER NOT NULL,
    response_summary TEXT NOT NULL,
    error_code TEXT NOT NULL,
    duration_ms INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, repository_id, delivery_id, attempt),
    FOREIGN KEY (workspace_id, repository_id, delivery_id) REFERENCES delivery.webhook_deliveries(workspace_id, repository_id, id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE delivery.webhook_attempts;
DROP TABLE delivery.webhook_deliveries;
DROP TABLE delivery.webhooks;
DROP TABLE delivery.release_attachments;
DROP TABLE delivery.releases;
