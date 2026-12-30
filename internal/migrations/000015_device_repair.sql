-- +goose Up
-- A revoked local identity must not prevent explicit re-pairing with a fresh secret.
ALTER TABLE devices.hosts ADD COLUMN local_digest TEXT;
CREATE UNIQUE INDEX devices_local_digest ON devices.hosts (local_digest) WHERE local_digest IS NOT NULL;
DROP INDEX devices.devices_single_local;
CREATE UNIQUE INDEX devices_single_local ON devices.hosts (local_host) WHERE local_host AND revoked_at IS NULL;
-- +goose Down
DROP INDEX devices.devices_single_local;
UPDATE devices.hosts SET local_host = false WHERE local_host AND revoked_at IS NOT NULL;
CREATE UNIQUE INDEX devices_single_local ON devices.hosts (local_host) WHERE local_host;
ALTER TABLE devices.hosts DROP COLUMN local_digest;
