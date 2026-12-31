-- +goose Up
CREATE SCHEMA mesh;
CREATE TABLE mesh.networks (
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    id TEXT NOT NULL,
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    cidr CIDR NOT NULL CHECK (family(cidr) = 4 AND masklen(cidr) = 24),
    issuer_binding TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, id),
    UNIQUE (workspace_id, name),
    UNIQUE (workspace_id, cidr)
);
CREATE TABLE mesh.members (
    workspace_id TEXT NOT NULL,
    id TEXT NOT NULL,
    network_id TEXT NOT NULL,
    device_name TEXT NOT NULL CHECK (char_length(device_name) BETWEEN 1 AND 80),
    approved_by TEXT NOT NULL,
    proof_hash TEXT NOT NULL,
    instance_id TEXT NOT NULL,
    address INET NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('pending','issuing','issued','installed','revoking','revoked')),
    invite_until TIMESTAMPTZ NOT NULL,
    valid_until TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, id),
    FOREIGN KEY (workspace_id,network_id) REFERENCES mesh.networks(workspace_id,id) ON DELETE CASCADE,
    UNIQUE (workspace_id,proof_hash),
    UNIQUE (workspace_id,instance_id)
);
CREATE UNIQUE INDEX mesh_live_address ON mesh.members(workspace_id,network_id,address) WHERE state <> 'revoked';
CREATE INDEX mesh_network_members ON mesh.members(workspace_id,network_id,id);

-- +goose Down
DROP TABLE mesh.members;
DROP TABLE mesh.networks;
DROP SCHEMA mesh;
