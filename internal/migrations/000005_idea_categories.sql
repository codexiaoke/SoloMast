-- +goose Up
-- Workspace-scoped custom idea categories so classification is persisted,
-- renameable, deletable, and isolated per workspace.

CREATE TABLE idea_categories (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_by TEXT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id)
);

CREATE UNIQUE INDEX idx_idea_categories_workspace_name_lower
    ON idea_categories (workspace_id, LOWER(name));

CREATE INDEX idx_idea_categories_workspace_sort
    ON idea_categories (workspace_id, sort_order ASC, created_at ASC, id ASC);

ALTER TABLE ideas
    ADD COLUMN category_id TEXT;

ALTER TABLE ideas
    ADD CONSTRAINT fk_ideas_category
    FOREIGN KEY (workspace_id, category_id)
    REFERENCES idea_categories (workspace_id, id)
    ON DELETE SET NULL;

CREATE INDEX idx_ideas_workspace_category_id
    ON ideas (workspace_id, category_id)
    WHERE category_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_ideas_workspace_category_id;
ALTER TABLE ideas DROP CONSTRAINT IF EXISTS fk_ideas_category;
ALTER TABLE ideas DROP COLUMN IF EXISTS category_id;
DROP TABLE IF EXISTS idea_categories;
