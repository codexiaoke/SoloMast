-- +goose Up
ALTER TABLE mesh.relays DROP CONSTRAINT relays_observed_state_check;
ALTER TABLE mesh.relays ADD CONSTRAINT relays_observed_state_check
    CHECK (observed_state IN ('listening','stopped','failed','mismatch','exhausted','unconfigured'));

CREATE TABLE mesh.relay_limits (
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    node TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1 CHECK (version > 0),
    mbps INTEGER NOT NULL CHECK (mbps BETWEEN 0 AND 100000),
    quota_mib INTEGER NOT NULL CHECK (quota_mib BETWEEN 0 AND 1000000000),
    period TEXT NOT NULL CHECK (period IN ('day','month')),
    observed_version INTEGER NOT NULL DEFAULT 0,
    sampled_at TIMESTAMPTZ,
    accounted_day TIMESTAMPTZ NOT NULL DEFAULT date_trunc('day',now(),'UTC'),
    exhausted BOOLEAN NOT NULL DEFAULT false,
    PRIMARY KEY (workspace_id,node)
);

CREATE TABLE mesh.relay_days (
    workspace_id TEXT NOT NULL,
    node TEXT NOT NULL,
    day TIMESTAMPTZ NOT NULL,
    used_bytes BIGINT NOT NULL DEFAULT 0 CHECK (used_bytes >= 0),
    held_bytes BIGINT NOT NULL DEFAULT 0 CHECK (held_bytes >= 0),
    by_slot JSONB NOT NULL DEFAULT '{}',
    PRIMARY KEY (workspace_id,node,day),
    FOREIGN KEY (workspace_id,node) REFERENCES mesh.relay_limits(workspace_id,node) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE mesh.relay_days;
DROP TABLE mesh.relay_limits;
ALTER TABLE mesh.relays DROP CONSTRAINT relays_observed_state_check;
UPDATE mesh.relays SET observed_state='failed' WHERE observed_state IN ('exhausted','unconfigured');
ALTER TABLE mesh.relays ADD CONSTRAINT relays_observed_state_check
    CHECK (observed_state IN ('listening','stopped','failed','mismatch'));
