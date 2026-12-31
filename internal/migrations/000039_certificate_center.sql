-- Preserve existing site-managed certificates while enabling shared issuers and deployment receipts.
-- +goose Up
ALTER TABLE ingress.resources DROP CONSTRAINT resources_kind_check;
ALTER TABLE ingress.resources ADD CONSTRAINT resources_kind_check
    CHECK (kind IN ('site','gateway','runtime','domain','certificate','template','acmeAccount','authority')),
    ADD COLUMN certificate_info JSONB NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE ingress.resources DROP COLUMN certificate_info, DROP CONSTRAINT resources_kind_check;
ALTER TABLE ingress.resources ADD CONSTRAINT resources_kind_check
    CHECK (kind IN ('site','gateway','runtime','domain','certificate','template'));
