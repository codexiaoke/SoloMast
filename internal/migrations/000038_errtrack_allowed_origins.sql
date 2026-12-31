-- +goose Up
-- Optional per-project Origin allowlist to restrict browser-exposed error ingest keys.
ALTER TABLE errtrack.sources
    ADD COLUMN allowed_origins TEXT[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE errtrack.sources
    DROP COLUMN IF EXISTS allowed_origins;
