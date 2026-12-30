-- +goose Up
ALTER TABLE delivery.repositories ADD COLUMN policy_version BIGINT NOT NULL DEFAULT 1;

-- The exact candidate identifies the merge even when the response never reaches the panel.
ALTER TABLE delivery.pull_requests
    ADD COLUMN merge_actor_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN merge_candidate JSONB;

-- Keep the latest usable registration, preferring a live key over an expired one.
WITH ranked AS (
    SELECT workspace_id, repository_id, id,
        row_number() OVER (PARTITION BY workspace_id, repository_id, fingerprint
            ORDER BY (expires_at > now()) DESC, created_at DESC, id DESC) AS position
    FROM delivery.repository_credentials
    WHERE kind = 'ssh' AND revoked_at IS NULL
)
UPDATE delivery.repository_credentials AS c SET revoked_at = now()
FROM ranked AS r WHERE c.workspace_id = r.workspace_id AND c.repository_id = r.repository_id
    AND c.id = r.id AND r.position > 1;

CREATE UNIQUE INDEX repository_credentials_unique_ssh
    ON delivery.repository_credentials (workspace_id, repository_id, fingerprint)
    WHERE kind = 'ssh' AND revoked_at IS NULL;

-- +goose Down
DROP INDEX delivery.repository_credentials_unique_ssh;
ALTER TABLE delivery.pull_requests DROP COLUMN merge_actor_id, DROP COLUMN merge_candidate;
ALTER TABLE delivery.repositories DROP COLUMN policy_version;
