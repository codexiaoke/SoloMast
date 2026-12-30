-- +goose Up
ALTER TABLE delivery.repositories ADD COLUMN allow_private_fork BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE delivery.webhooks ADD COLUMN config_version BIGINT NOT NULL DEFAULT 1;
ALTER TABLE delivery.webhook_deliveries ADD COLUMN webhook_config_version BIGINT NOT NULL DEFAULT 1;
ALTER TABLE delivery.repository_mirrors ADD COLUMN approved_force_actions JSONB NOT NULL DEFAULT '[]'::jsonb;

-- Pre-upgrade payloads cannot prove which endpoint originally received them.
UPDATE delivery.webhooks w SET config_version = 2
WHERE EXISTS (SELECT 1 FROM delivery.webhook_deliveries d
              WHERE d.workspace_id = w.workspace_id AND d.webhook_id = w.id);

-- A restore must not revive subscriptions on repositories deleted before this upgrade.
UPDATE delivery.webhooks w SET active = false, updated_at = clock_timestamp()
WHERE w.active AND EXISTS (
    SELECT 1 FROM delivery.repositories r WHERE r.workspace_id = w.workspace_id
    AND r.id = w.repository_id AND r.deleted_at IS NOT NULL);

-- Preserve pull read-only protection when retiring a legacy two-way setup.
UPDATE delivery.repository_mirrors m
SET enabled = false, scheduled_operation_id = '', next_sync_at = NULL, status = 'idle',
    active_operation_id = '', operation_actor = NULL, approved_force_refs = '{}', updated_at = clock_timestamp()
WHERE m.enabled AND m.direction = 'push' AND EXISTS (
    SELECT 1 FROM delivery.repositories r WHERE r.workspace_id = m.workspace_id AND r.id = m.repository_id
    AND (r.fork_private_upstream OR r.deleted_at IS NOT NULL OR EXISTS (
        SELECT 1 FROM delivery.repository_mirrors p WHERE p.workspace_id = m.workspace_id
        AND p.repository_id = m.repository_id AND p.direction = 'pull' AND p.enabled)));

-- +goose Down
ALTER TABLE delivery.repository_mirrors DROP COLUMN approved_force_actions;
ALTER TABLE delivery.webhook_deliveries DROP COLUMN webhook_config_version;
ALTER TABLE delivery.webhooks DROP COLUMN config_version;
ALTER TABLE delivery.repositories DROP COLUMN allow_private_fork;
