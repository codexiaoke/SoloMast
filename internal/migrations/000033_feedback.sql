-- +goose Up
CREATE SCHEMA IF NOT EXISTS feedback;

CREATE TABLE feedback.portals (
    id                 TEXT PRIMARY KEY,
    workspace_id       TEXT NOT NULL,
    project_id         TEXT NOT NULL,
    slug               TEXT NOT NULL,
    enabled            BOOLEAN NOT NULL DEFAULT false,
    display_name       TEXT NOT NULL DEFAULT '',
    welcome_message    TEXT NOT NULL DEFAULT '',
    accent_color       TEXT NOT NULL DEFAULT '#4f46e5',
    allow_public_board BOOLEAN NOT NULL DEFAULT true,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, project_id),
    UNIQUE (slug),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects.projects (workspace_id, id) ON DELETE CASCADE
);

CREATE TABLE feedback.items (
    id                  TEXT PRIMARY KEY,
    workspace_id        TEXT NOT NULL,
    project_id          TEXT NOT NULL,
    tracking_code       TEXT NOT NULL,
    tracking_token_hash TEXT NOT NULL DEFAULT '',
    category            TEXT NOT NULL,
    source              TEXT NOT NULL,
    status              TEXT NOT NULL DEFAULT 'triage',
    is_public           BOOLEAN NOT NULL DEFAULT false,
    title               TEXT NOT NULL,
    detail              TEXT NOT NULL DEFAULT '',
    reporter_name       TEXT NOT NULL DEFAULT '',
    reporter_contact    TEXT NOT NULL DEFAULT '',
    app_version         TEXT NOT NULL DEFAULT '',
    public_reply        TEXT NOT NULL DEFAULT '',
    internal_notes      TEXT NOT NULL DEFAULT '',
    linked_work_item_id TEXT,
    merged_into_id      TEXT,
    shipped_version     TEXT NOT NULL DEFAULT '',
    upvote_count        INTEGER NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, tracking_code),
    UNIQUE (workspace_id, project_id, id),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects.projects (workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, project_id, linked_work_item_id)
        REFERENCES projects.work_items (workspace_id, project_id, id) ON DELETE SET NULL (linked_work_item_id),
    FOREIGN KEY (workspace_id, project_id, merged_into_id)
        REFERENCES feedback.items (workspace_id, project_id, id) ON DELETE SET NULL (merged_into_id),
    CHECK (category IN ('bug', 'feature', 'ux', 'other')),
    CHECK (source IN ('public_portal', 'manual', 'open_api')),
    CHECK (status IN ('triage', 'planned', 'in_progress', 'shipped', 'closed', 'duplicate')),
    CHECK (merged_into_id IS NULL OR merged_into_id <> id),
    CHECK (upvote_count >= 0)
);

CREATE UNIQUE INDEX idx_feedback_items_token_hash
    ON feedback.items (tracking_token_hash)
    WHERE tracking_token_hash <> '';

CREATE INDEX idx_feedback_items_workspace_list
    ON feedback.items (workspace_id, created_at DESC, id DESC);

CREATE INDEX idx_feedback_items_public_board
    ON feedback.items (workspace_id, project_id, is_public, upvote_count DESC, created_at DESC);

CREATE TABLE feedback.votes (
    item_id    TEXT NOT NULL REFERENCES feedback.items (id) ON DELETE CASCADE,
    voter_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (item_id, voter_hash)
);

-- +goose Down
DROP TABLE IF EXISTS feedback.votes;
DROP TABLE IF EXISTS feedback.items;
DROP TABLE IF EXISTS feedback.portals;
DROP SCHEMA IF EXISTS feedback;
