-- +goose Up
CREATE TABLE mesh.relays (
    workspace_id TEXT NOT NULL,
    network_id TEXT NOT NULL,
    slot TEXT NOT NULL,
    binding TEXT NOT NULL,
    enabled BOOLEAN NOT NULL,
    version INTEGER NOT NULL CHECK (version > 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    observed_version INTEGER NOT NULL DEFAULT 0,
    observed_state TEXT NOT NULL DEFAULT 'stopped' CHECK (observed_state IN ('listening','stopped','failed','mismatch')),
    sampled_at TIMESTAMPTZ,
    PRIMARY KEY (workspace_id, network_id, slot),
    UNIQUE (workspace_id, slot),
    FOREIGN KEY (workspace_id, network_id) REFERENCES mesh.networks(workspace_id, id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE mesh.relays;
