-- Keep ACME credentials out of public site versions and renewal job payloads.
-- +goose Up
CREATE TABLE ingress.acme_accounts (
    workspace_id TEXT NOT NULL REFERENCES access.workspaces(id) ON DELETE CASCADE,
    email TEXT NOT NULL,
    encrypted_key TEXT NOT NULL,
    PRIMARY KEY(workspace_id,email)
);

CREATE TABLE ingress.site_tls (
    workspace_id TEXT NOT NULL,
    site_id TEXT NOT NULL,
    chain TEXT NOT NULL,
    encrypted_key TEXT NOT NULL,
    renew_after TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(workspace_id,site_id),
    FOREIGN KEY(workspace_id,site_id) REFERENCES ingress.resources(workspace_id,id) ON DELETE CASCADE
);

ALTER TABLE ingress.resources
    ADD COLUMN tls_expires TIMESTAMPTZ,
    ADD COLUMN tls_state TEXT NOT NULL DEFAULT '',
    ADD COLUMN tls_owner TEXT NOT NULL DEFAULT '',
    ADD COLUMN tls_retry TIMESTAMPTZ;

CREATE INDEX ingress_due_tls ON ingress.resources(tls_retry) WHERE tls_retry IS NOT NULL;

-- +goose Down
DROP INDEX ingress.ingress_due_tls;
ALTER TABLE ingress.resources DROP COLUMN tls_expires, DROP COLUMN tls_state, DROP COLUMN tls_owner, DROP COLUMN tls_retry;
DROP TABLE ingress.site_tls, ingress.acme_accounts;
