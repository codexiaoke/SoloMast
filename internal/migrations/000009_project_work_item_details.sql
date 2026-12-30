-- +goose Up
-- Legacy records have no shared hierarchy. Never infer project relationships from private data.
ALTER TABLE projects.work_items
    ADD COLUMN parent_id TEXT,
    ADD COLUMN agent_details JSONB,
    ADD CONSTRAINT work_items_project_identity UNIQUE (workspace_id, project_id, id),
    ADD CONSTRAINT work_items_parent_scope CHECK (parent_id IS NULL OR (project_id IS NOT NULL AND parent_id <> id)),
    ADD CONSTRAINT work_items_parent_fk FOREIGN KEY (workspace_id, project_id, parent_id)
        REFERENCES projects.work_items (workspace_id, project_id, id) ON DELETE SET NULL (parent_id);

CREATE INDEX work_items_parent_idx ON projects.work_items (workspace_id, project_id, parent_id)
    WHERE parent_id IS NOT NULL;

-- +goose Down
ALTER TABLE projects.work_items
    DROP CONSTRAINT work_items_parent_fk,
    DROP CONSTRAINT work_items_project_identity,
    DROP COLUMN parent_id,
    DROP COLUMN agent_details;
