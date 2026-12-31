-- Keep editable definitions separate from the version last accepted by the host.
-- +goose Up
CREATE SCHEMA ingress;
CREATE TABLE ingress.resources (
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    id TEXT NOT NULL, kind TEXT NOT NULL CHECK (kind IN ('site','gateway','runtime','domain','certificate','template')),
    device_id TEXT NOT NULL, name TEXT NOT NULL, revision INTEGER NOT NULL,
    applied INTEGER NOT NULL DEFAULT 0,
    state TEXT NOT NULL DEFAULT 'draft', operation TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id,id)
);
CREATE UNIQUE INDEX ingress_resource_name ON ingress.resources (workspace_id,kind,device_id,lower(name)) WHERE state <> 'removed';
CREATE UNIQUE INDEX ingress_device_gateway ON ingress.resources (workspace_id,device_id) WHERE kind='gateway' AND state <> 'removed';
CREATE TABLE ingress.versions (
    workspace_id TEXT NOT NULL, id TEXT NOT NULL, revision INTEGER NOT NULL,
    spec JSONB NOT NULL, encrypted_key TEXT NOT NULL, author TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id,id,revision),
    FOREIGN KEY (workspace_id,id) REFERENCES ingress.resources(workspace_id,id) ON DELETE CASCADE
);
-- +goose Down
DROP TABLE ingress.versions, ingress.resources;
DROP SCHEMA ingress;
