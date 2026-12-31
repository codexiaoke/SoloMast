-- Only annotations live here. Runtime bindings follow the owning modules' confirmed revisions.
-- +goose Up
CREATE SCHEMA topology;
CREATE TABLE topology.resources (
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    id TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('database', 'storage', 'tunnel', 'external')),
    label TEXT NOT NULL CHECK (char_length(label) BETWEEN 1 AND 100),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, id),
    UNIQUE (workspace_id, kind, label)
);
CREATE TABLE topology.links (
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    id TEXT NOT NULL,
    consumer_id TEXT NOT NULL,
    provider_id TEXT NOT NULL,
    relation TEXT NOT NULL CHECK (relation IN ('requires', 'optional', 'related')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, id),
    UNIQUE (workspace_id, consumer_id, provider_id),
    CHECK (consumer_id <> provider_id)
);
CREATE INDEX topology_provider ON topology.links (workspace_id, provider_id, consumer_id);

-- +goose Down
DROP TABLE topology.links;
DROP TABLE topology.resources;
DROP SCHEMA topology;
