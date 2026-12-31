-- +goose Up
ALTER TABLE delivery.repositories
    ADD COLUMN homepage TEXT NOT NULL DEFAULT '',
    ADD COLUMN topics TEXT[] NOT NULL DEFAULT '{}';

CREATE TABLE delivery.repository_stars (
    workspace_id  TEXT NOT NULL,
    repository_id TEXT NOT NULL,
    user_id       TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, repository_id, user_id),
    FOREIGN KEY (repository_id) REFERENCES delivery.repositories(id) ON DELETE CASCADE
);

CREATE INDEX idx_repository_stars_user
    ON delivery.repository_stars (workspace_id, user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS delivery.repository_stars;

ALTER TABLE delivery.repositories
    DROP COLUMN IF EXISTS topics,
    DROP COLUMN IF EXISTS homepage;
