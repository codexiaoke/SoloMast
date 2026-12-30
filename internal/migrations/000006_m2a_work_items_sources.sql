-- +goose Up
-- M2-A schema: workspace-scoped work items (project tasks, personal tasks, inbox)
-- and multi-source project bindings supporting normalized import deduplication.

CREATE TABLE work_items (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    project_id TEXT,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'todo'
        CHECK (status IN ('inbox', 'todo', 'doing', 'review', 'done', 'canceled')),
    priority TEXT NOT NULL DEFAULT 'medium'
        CHECK (priority IN ('low', 'medium', 'high', 'urgent')),
    assignee_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    due_date DATE,
    planned_date DATE,
    personal_only BOOLEAN NOT NULL DEFAULT FALSE,
    tags TEXT[] NOT NULL DEFAULT '{}',
    created_by TEXT NOT NULL REFERENCES users(id),
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX idx_work_items_workspace_project
    ON work_items (workspace_id, project_id, status, updated_at DESC)
    WHERE project_id IS NOT NULL;

CREATE INDEX idx_work_items_workspace_assignee
    ON work_items (workspace_id, assignee_id, status, planned_date ASC NULLS LAST, due_date ASC NULLS LAST);

CREATE INDEX idx_work_items_workspace_created
    ON work_items (workspace_id, created_by, personal_only, updated_at DESC);

CREATE TABLE project_sources (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    project_id TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('git_repo', 'local_dir', 'service')),
    label TEXT NOT NULL DEFAULT '',
    locator TEXT NOT NULL,
    normalized_locator TEXT NOT NULL,
    branch TEXT NOT NULL DEFAULT '',
    device_label TEXT NOT NULL DEFAULT '',
    sync_state TEXT NOT NULL DEFAULT 'unknown'
        CHECK (sync_state IN ('clean', 'dirty', 'ahead', 'behind', 'unknown')),
    created_by TEXT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, id),
    UNIQUE (workspace_id, project_id, kind, normalized_locator),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects (workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX idx_project_sources_workspace_locator
    ON project_sources (workspace_id, normalized_locator);

CREATE INDEX idx_project_sources_workspace_project
    ON project_sources (workspace_id, project_id, created_at ASC);

-- +goose Down
DROP TABLE IF EXISTS project_sources;
DROP TABLE IF EXISTS work_items;
