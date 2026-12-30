-- Keep subscription eligibility independent of signing key rotation and retire untrusted historical summaries.
-- +goose Up
ALTER TABLE delivery.webhooks ADD COLUMN effective_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp();
UPDATE delivery.webhooks SET effective_at = COALESCE(updated_at, created_at);

UPDATE delivery.webhook_deliveries SET last_response_summary = '[REDACTED]'
WHERE last_response_summary NOT IN ('', '[REDACTED]');
UPDATE delivery.webhook_attempts SET response_summary = '[REDACTED]'
WHERE response_summary NOT IN ('', '[REDACTED]');

DROP INDEX delivery.webhook_outbox_pending;
CREATE INDEX webhook_outbox_pending ON delivery.webhook_outbox (workspace_id, created_at, id)
    WHERE dispatched_at IS NULL;

-- +goose Down
-- Discarded response bodies cannot safely be reconstructed.
DROP INDEX delivery.webhook_outbox_pending;
CREATE INDEX webhook_outbox_pending ON delivery.webhook_outbox (created_at, id) WHERE dispatched_at IS NULL;
ALTER TABLE delivery.webhooks DROP COLUMN effective_at;
