-- +goose Up
-- Preserve the last observation independently of live control connections.
CREATE SCHEMA devices;
CREATE TABLE devices.hosts (
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    id TEXT NOT NULL,
    local_host BOOLEAN NOT NULL,
    public_key BYTEA NOT NULL,
    last_seen TIMESTAMPTZ,
    snapshot JSONB NOT NULL DEFAULT '{}',
    revoked_at TIMESTAMPTZ,
    PRIMARY KEY (workspace_id,id),
    UNIQUE (public_key)
);
CREATE UNIQUE INDEX devices_single_local ON devices.hosts(local_host) WHERE local_host;
CREATE TABLE devices.invites (
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    digest TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (workspace_id,digest)
);
CREATE TABLE devices.actions (
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    id TEXT NOT NULL,
    device_id TEXT NOT NULL,
    actor_id TEXT NOT NULL,
    action TEXT NOT NULL,
    result TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id,id)
);
-- +goose Down
DROP TABLE devices.actions, devices.invites, devices.hosts;
DROP SCHEMA devices;
