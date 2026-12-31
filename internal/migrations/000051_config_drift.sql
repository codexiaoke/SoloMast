-- +goose Up
ALTER TABLE ingress.resources ADD COLUMN applied_digest TEXT NOT NULL DEFAULT '',
    ADD COLUMN applied_ports TEXT NOT NULL DEFAULT '';
CREATE TABLE configs.drift_hosts (
    workspace_id TEXT NOT NULL,
    device_id TEXT NOT NULL,
    enabled_by TEXT NOT NULL DEFAULT '',
    checked_at TIMESTAMPTZ,
    issue TEXT NOT NULL DEFAULT '',
    generation BIGINT NOT NULL DEFAULT 1,
    items JSONB NOT NULL DEFAULT '[]',
    PRIMARY KEY (workspace_id, device_id),
    FOREIGN KEY (workspace_id, device_id) REFERENCES devices.hosts(workspace_id, id) ON DELETE CASCADE
);
CREATE TABLE configs.drift_events (
    workspace_id TEXT NOT NULL,
    device_id TEXT NOT NULL,
    id TEXT NOT NULL,
    item_id TEXT NOT NULL,
    actor_id TEXT NOT NULL,
    action TEXT NOT NULL,
    version INTEGER NOT NULL,
    actual TEXT NOT NULL,
    expected TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (workspace_id, id),
    FOREIGN KEY (workspace_id, device_id) REFERENCES configs.drift_hosts(workspace_id, device_id) ON DELETE CASCADE
);
CREATE INDEX drift_history ON configs.drift_events(workspace_id, device_id, item_id, created_at DESC);

-- +goose Down
ALTER TABLE ingress.resources DROP COLUMN applied_digest, DROP COLUMN applied_ports;
DROP TABLE configs.drift_events, configs.drift_hosts;
