-- +goose Up
-- Each revision is immutable. A project path belongs to exactly one source throughout its history.
CREATE TABLE projects.document_versions (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    document_id TEXT NOT NULL,
    version INTEGER NOT NULL CHECK (version > 0),
    path TEXT NOT NULL,
    repository TEXT NOT NULL DEFAULT '',
    commit_hash TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL,
    category TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('draft', 'discussion', 'review', 'confirmed', 'archived')),
    summary TEXT NOT NULL,
    decision TEXT NOT NULL DEFAULT '',
    markdown TEXT NOT NULL,
    sections JSONB NOT NULL DEFAULT '[]',
    work_item_ids TEXT[] NOT NULL DEFAULT '{}',
    agent_id TEXT NOT NULL,
    agent_name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects.projects(workspace_id, id) ON DELETE CASCADE,
    UNIQUE (workspace_id, project_id, document_id, version),
    UNIQUE (workspace_id, project_id, repository, path, version)
);

CREATE TABLE projects.document_reviews (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    document_id TEXT NOT NULL,
    version INTEGER NOT NULL,
    heading_line INTEGER NOT NULL DEFAULT 0,
    body TEXT NOT NULL,
    agent_id TEXT NOT NULL,
    agent_name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'accepted', 'declined', 'deferred')),
    resolution TEXT NOT NULL DEFAULT '',
    resolved_by TEXT NOT NULL DEFAULT '',
    FOREIGN KEY (workspace_id, project_id, document_id, version)
        REFERENCES projects.document_versions (workspace_id, project_id, document_id, version) ON DELETE CASCADE
);
CREATE INDEX document_reviews_version_idx ON projects.document_reviews (workspace_id, project_id, document_id, version);

-- +goose Down
DROP TABLE projects.document_reviews;
DROP TABLE projects.document_versions;
