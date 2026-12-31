package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/backups"
	"solomast/internal/platform/id"
)

// newRedactedBackupProvider collects strictly non-secret workspace or project rows
// for .tar.gz backup snapshots at the composition root without cross-pgstore imports.
func newRedactedBackupProvider(pool *pgxpool.Pool) backups.SnapshotDataProvider {
	return func(ctx context.Context, workspaceID id.WorkspaceID, projectID *id.ProjectID, sections []string) (backups.ExportPayload, error) {
		payload := make(backups.ExportPayload, len(sections))
		ws := workspaceID.String()
		var prj string
		if projectID != nil && !projectID.IsZero() {
			prj = projectID.String()
		}

		for _, sec := range sections {
			rows, err := exportRedactedSection(ctx, pool, ws, prj, sec)
			if err != nil {
				return nil, fmt.Errorf("export section %s: %w", sec, err)
			}
			payload[sec] = backups.SectionExport{Count: len(rows), Rows: rows}
		}
		return payload, nil
	}
}

func exportRedactedSection(ctx context.Context, pool *pgxpool.Pool, wsID, prjID, section string) ([]map[string]any, error) {
	var sqlText string
	var args []any

	switch section {
	case "projects":
		if prjID != "" {
			sqlText = `SELECT row_to_json(t) FROM (SELECT id, workspace_id, name, slug, summary, stage, visibility, repo_url, created_at, updated_at FROM projects.projects WHERE workspace_id = $1 AND id = $2 ORDER BY created_at ASC) t`
			args = []any{wsID, prjID}
		} else {
			sqlText = `SELECT row_to_json(t) FROM (SELECT id, workspace_id, name, slug, summary, stage, visibility, repo_url, created_at, updated_at FROM projects.projects WHERE workspace_id = $1 ORDER BY created_at ASC) t`
			args = []any{wsID}
		}
	case "work_items":
		if prjID != "" {
			sqlText = `SELECT row_to_json(t) FROM (SELECT id, workspace_id, project_id, title, status, priority, due_date, created_at, updated_at FROM projects.work_items WHERE workspace_id = $1 AND project_id = $2 ORDER BY created_at ASC) t`
			args = []any{wsID, prjID}
		} else {
			sqlText = `SELECT row_to_json(t) FROM (SELECT id, workspace_id, project_id, title, status, priority, due_date, created_at, updated_at FROM projects.work_items WHERE workspace_id = $1 ORDER BY created_at ASC) t`
			args = []any{wsID}
		}
	case "documents":
		if prjID != "" {
			sqlText = `SELECT row_to_json(t) FROM (SELECT id, workspace_id, project_id, title, kind, content_md, created_at, updated_at FROM projects.documents WHERE workspace_id = $1 AND project_id = $2 ORDER BY created_at ASC) t`
			args = []any{wsID, prjID}
		} else {
			sqlText = `SELECT row_to_json(t) FROM (SELECT id, workspace_id, project_id, title, kind, content_md, created_at, updated_at FROM projects.documents WHERE workspace_id = $1 ORDER BY created_at ASC) t`
			args = []any{wsID}
		}
	case "ideas":
		sqlText = `SELECT row_to_json(t) FROM (SELECT id, workspace_id, title, body, stage, created_at, updated_at FROM projects.ideas WHERE workspace_id = $1 ORDER BY created_at ASC) t`
		args = []any{wsID}
	case "feedback":
		if prjID != "" {
			sqlText = `SELECT row_to_json(t) FROM (SELECT id, workspace_id, project_id, title, kind, status, upvote_count, created_at, updated_at FROM feedback.items WHERE workspace_id = $1 AND project_id = $2 ORDER BY created_at ASC) t`
			args = []any{wsID, prjID}
		} else {
			sqlText = `SELECT row_to_json(t) FROM (SELECT id, workspace_id, project_id, title, kind, status, upvote_count, created_at, updated_at FROM feedback.items WHERE workspace_id = $1 ORDER BY created_at ASC) t`
			args = []any{wsID}
		}
	case "errors":
		if prjID != "" {
			sqlText = `SELECT row_to_json(t) FROM (SELECT id, workspace_id, project_id, short_code, exception_type, title, level, status, event_count, first_seen_at, last_seen_at FROM errtrack.issues WHERE workspace_id = $1 AND project_id = $2 ORDER BY first_seen_at ASC) t`
			args = []any{wsID, prjID}
		} else {
			sqlText = `SELECT row_to_json(t) FROM (SELECT id, workspace_id, project_id, short_code, exception_type, title, level, status, event_count, first_seen_at, last_seen_at FROM errtrack.issues WHERE workspace_id = $1 ORDER BY first_seen_at ASC) t`
			args = []any{wsID}
		}
	case "distributions":
		if prjID != "" {
			sqlText = `SELECT row_to_json(t) FROM (SELECT id, workspace_id, project_id, slug, name, default_channel, public_enabled, created_at, updated_at FROM artifacts.apps WHERE workspace_id = $1 AND project_id = $2 ORDER BY created_at ASC) t`
			args = []any{wsID, prjID}
		} else {
			sqlText = `SELECT row_to_json(t) FROM (SELECT id, workspace_id, project_id, slug, name, default_channel, public_enabled, created_at, updated_at FROM artifacts.apps WHERE workspace_id = $1 ORDER BY created_at ASC) t`
			args = []any{wsID}
		}
	default:
		return []map[string]any{}, nil
	}

	rows, err := pool.Query(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]map[string]any, 0)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var obj map[string]any
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, err
		}
		out = append(out, obj)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
