-- +goose Up
ALTER TABLE delivery.repositories
    ADD COLUMN description TEXT NOT NULL DEFAULT '' CHECK (char_length(description) <= 1000),
    ADD COLUMN archived_at TIMESTAMPTZ,
    ADD COLUMN deleted_at TIMESTAMPTZ,
    ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- Retries must agree even if the first prepare never reached the Git host.
    ADD COLUMN init_readme BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN gitignore_template TEXT NOT NULL DEFAULT '',
    ADD COLUMN license_template TEXT NOT NULL DEFAULT '';

CREATE TABLE delivery.repository_paths (
    workspace_id TEXT NOT NULL,
    name TEXT NOT NULL CHECK (name ~ '^[a-z0-9][a-z0-9._-]{0,62}$'),
    repository_id TEXT NOT NULL,
    retired_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, name),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES delivery.repositories(workspace_id, id)
);

CREATE UNIQUE INDEX repository_active_path ON delivery.repository_paths (workspace_id, repository_id)
    WHERE retired_at IS NULL;

INSERT INTO delivery.repository_paths (workspace_id, name, repository_id, created_at)
SELECT workspace_id, name, id, created_at FROM delivery.repositories;

-- +goose Down
DROP TABLE delivery.repository_paths;
ALTER TABLE delivery.repositories
    DROP COLUMN license_template,
    DROP COLUMN gitignore_template,
    DROP COLUMN init_readme,
    DROP COLUMN updated_at,
    DROP COLUMN deleted_at,
    DROP COLUMN archived_at,
    DROP COLUMN description;
