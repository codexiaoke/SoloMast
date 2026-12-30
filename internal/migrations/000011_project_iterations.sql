-- +goose Up
CREATE TABLE projects.iterations (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    version INTEGER NOT NULL CHECK (version > 0),
    title TEXT NOT NULL,
    goal TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('planned', 'active', 'completed', 'canceled')),
    start_date DATE,
    target_date DATE,
    blocker TEXT NOT NULL,
    delivery TEXT NOT NULL,
    acceptance TEXT NOT NULL,
    work_item_ids TEXT[] NOT NULL DEFAULT '{}',
    releases JSONB NOT NULL DEFAULT '[]',
    agent_id TEXT NOT NULL,
    agent_name TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (start_date IS NULL OR target_date IS NULL OR start_date <= target_date),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects.projects(workspace_id, id) ON DELETE CASCADE,
    UNIQUE (workspace_id, project_id, id),
    UNIQUE (workspace_id, project_id, title)
);

CREATE TABLE projects.milestones (
    id TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    iteration_id TEXT,
    version INTEGER NOT NULL CHECK (version > 0),
    title TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('planned', 'active', 'reached', 'canceled')),
    target_date DATE,
    reached_on DATE,
    result TEXT NOT NULL,
    agent_id TEXT NOT NULL,
    agent_name TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((status = 'reached') = (reached_on IS NOT NULL)),
    FOREIGN KEY (workspace_id, project_id) REFERENCES projects.projects(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, project_id, iteration_id) REFERENCES projects.iterations(workspace_id, project_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX milestones_title_idx ON projects.milestones (workspace_id, project_id, iteration_id, title) NULLS NOT DISTINCT;

-- +goose Down
DROP TABLE projects.milestones;
DROP TABLE projects.iterations;
