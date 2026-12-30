-- +goose Up
ALTER TABLE agents.agent_reports
    ADD COLUMN work_item_id TEXT,
    ADD COLUMN depends_on TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN files TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN artifacts TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT agent_report_task_project_fk
        FOREIGN KEY (workspace_id, project_id, work_item_id)
        REFERENCES projects.work_items(workspace_id, project_id, id) ON DELETE SET NULL (work_item_id);

CREATE INDEX agent_reports_project_agent_time_idx
    ON agents.agent_reports(workspace_id, project_id, agent_id, created_at DESC, id DESC)
    WHERE project_id IS NOT NULL;

-- +goose Down
DROP INDEX agents.agent_reports_project_agent_time_idx;
ALTER TABLE agents.agent_reports
    DROP CONSTRAINT agent_report_task_project_fk,
    DROP COLUMN work_item_id,
    DROP COLUMN depends_on,
    DROP COLUMN files,
    DROP COLUMN artifacts;
