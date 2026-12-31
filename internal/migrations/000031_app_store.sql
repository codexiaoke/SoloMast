-- +goose Up
CREATE SCHEMA appstore;
CREATE TABLE appstore.sources (
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    id TEXT NOT NULL, name TEXT NOT NULL, kind TEXT NOT NULL CHECK (kind IN ('public','private','local')),
    url TEXT NOT NULL, credential TEXT NOT NULL, releases JSONB NOT NULL,
    revision INTEGER NOT NULL DEFAULT 1, updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id,id), UNIQUE (workspace_id,name)
);
CREATE TABLE appstore.instances (
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    id TEXT NOT NULL, device_id TEXT NOT NULL, name TEXT NOT NULL,
    source_id TEXT NOT NULL, source_name TEXT NOT NULL, app TEXT NOT NULL,
    locked BOOLEAN NOT NULL DEFAULT false, state TEXT NOT NULL, generation INTEGER NOT NULL,
    revision INTEGER NOT NULL, updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id,id)
);
CREATE UNIQUE INDEX app_instances_names ON appstore.instances(workspace_id,device_id,name) WHERE state <> 'removed';
CREATE TABLE appstore.revisions (
    workspace_id TEXT NOT NULL, instance_id TEXT NOT NULL,
    revision INTEGER NOT NULL, author TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    release JSONB NOT NULL, compose TEXT NOT NULL, params JSONB NOT NULL, secrets TEXT NOT NULL,
    PRIMARY KEY (workspace_id,instance_id,revision),
    FOREIGN KEY (workspace_id,instance_id) REFERENCES appstore.instances(workspace_id,id) ON DELETE CASCADE
);
-- +goose Down
DROP TABLE appstore.revisions, appstore.instances, appstore.sources;
DROP SCHEMA appstore;
