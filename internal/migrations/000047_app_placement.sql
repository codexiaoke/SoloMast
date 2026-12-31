-- +goose Up
-- A reservation or transport error changes operational state without proving removal.
ALTER TABLE appstore.instances ADD COLUMN placement_confirmed_at TIMESTAMPTZ;
UPDATE appstore.instances
SET placement_confirmed_at = updated_at
WHERE state IN ('running','stopped','degraded','backup_failed');

-- +goose Down
ALTER TABLE appstore.instances DROP COLUMN placement_confirmed_at;
