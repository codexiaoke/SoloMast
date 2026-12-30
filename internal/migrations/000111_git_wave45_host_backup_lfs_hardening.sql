-- +goose Up
ALTER TABLE delivery.repositories ADD COLUMN restore_operation_id TEXT NOT NULL DEFAULT '';
ALTER TABLE delivery.repository_backups ADD COLUMN restore_source_id TEXT NOT NULL DEFAULT '';

CREATE TABLE delivery.webhook_outbox (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    dispatched_at TIMESTAMPTZ,
    UNIQUE (workspace_id, repository_id, event_id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id)
);
CREATE INDEX webhook_outbox_pending ON delivery.webhook_outbox (created_at, id) WHERE dispatched_at IS NULL;

-- +goose Down
DROP TABLE delivery.webhook_outbox;
ALTER TABLE delivery.repository_backups DROP COLUMN restore_source_id;
ALTER TABLE delivery.repositories DROP COLUMN restore_operation_id;
