// Package pgstore owns configuration publications and service-scoped receipts.
package pgstore

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/access"
	"solomast/internal/configs"
	"solomast/internal/platform/pgdb"
)

// Store receives transaction-aware auditing from the composition root.
type Store struct {
	Pool  *pgxpool.Pool
	Audit func(context.Context, pgx.Tx, access.AuditEntry) error
}

func check(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return configs.Denied()
	}
	return err
}

func authorize(ctx context.Context, tx pgx.Tx, a configs.Actor, project string, write bool) (bool, error) {
	var role string
	// Lock the grant through the write so revocation cannot race a publication.
	err := tx.QueryRow(ctx, `SELECT m.role FROM access.workspace_members m JOIN access.users u ON u.id=m.user_id
 WHERE m.workspace_id=$1 AND m.user_id=$2 AND u.is_active FOR SHARE OF m,u`, a.Workspace, a.User).Scan(&role)
	if err != nil {
		return false, check(err)
	}
	if a.Agent.IsZero() {
		manage := role == "owner" || role == "admin"
		if write && !manage {
			return false, configs.Denied()
		}
		return manage, nil
	}
	if project == "" {
		return false, configs.Denied()
	}
	var all bool
	err = tx.QueryRow(ctx, `SELECT all_projects FROM agents.external_agents WHERE workspace_id=$1 AND id=$2 AND created_by=$3
 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at>now()) AND (NOT $4 OR permission_mode<>'read_only') FOR SHARE`, a.Workspace, a.Agent, a.User, write).Scan(&all)
	if err != nil {
		return false, check(err)
	}
	if !all {
		var ok bool
		err = tx.QueryRow(ctx, `SELECT true FROM agents.agent_project_grants WHERE workspace_id=$1 AND agent_id=$2 AND project_id=$3
 AND (expires_at IS NULL OR expires_at>now()) AND (NOT $4 OR permission_mode<>'read_only') FOR SHARE`, a.Workspace, a.Agent, project, write).Scan(&ok)
	}
	return false, check(err)
}

const fields = `id,coalesce(project_id,''),environment,service_id,name,format,content,removed,revision,state,author,reviewer,created_at`

func revision(row pgx.CollectableRow) (configs.Revision, error) {
	var r configs.Revision
	var created time.Time
	e := &r.Entry
	err := row.Scan(&r.ID, &e.ProjectID, &e.Environment, &e.ServiceID, &e.Name, &e.Format, &e.Content, &e.Removed, &r.Revision, &r.State, &r.Author, &r.Reviewer, &created)
	r.CreatedAt = created.UTC().Format(time.RFC3339)
	return r, err
}

func entries(ctx context.Context, tx pgx.Tx, ws, project string, policies bool) ([]configs.Revision, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT ON (project_id,environment,service_id,name) `+fields+`
 FROM configs.changes WHERE workspace_id=$1 AND state='published'
 AND (project_id IS NULL OR project_id=$2 OR ($3 AND format='policy'))
 ORDER BY project_id,environment,service_id,name,revision DESC`, ws, project, policies)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, revision)
}

func load(ctx context.Context, tx pgx.Tx, a configs.Actor, p string, write bool) (configs.Index, error) {
	var out configs.Index
	manage, err := authorize(ctx, tx, a, p, write)
	if err != nil {
		return out, err
	}
	out.CanManage = manage
	w := a.Workspace.String()
	// A workspace publication also affects projects with no local overrides.
	// Acquire the parent locks in a stable order before enumerating services.
	if write {
		if _, err = tx.Exec(ctx, `SELECT id FROM access.workspaces WHERE id=$1 FOR UPDATE`, w); err != nil {
			return out, err
		}
		if _, err = tx.Exec(ctx, `SELECT id FROM projects.projects WHERE workspace_id=$1 AND ($2='' OR id=$2) ORDER BY id FOR UPDATE`, w, p); err != nil {
			return out, err
		}
	}
	rows, err := tx.Query(ctx, `SELECT p.id,p.name,
 ARRAY(SELECT DISTINCT environment FROM projects.environment_services s WHERE s.workspace_id=p.workspace_id AND s.project_id=p.id ORDER BY environment),
 (SELECT count(*) FROM configs.changes c WHERE c.workspace_id=p.workspace_id AND c.project_id=p.id AND c.state='pending') AS pending
 FROM projects.projects p WHERE p.workspace_id=$1 AND ($2='' OR p.id=$2) ORDER BY pending DESC,p.name,p.id`, w, p)
	if err != nil {
		return out, err
	}
	out.Projects, err = pgx.CollectRows(rows, pgx.RowToStructByPos[configs.Project])
	if err != nil {
		return out, err
	}
	if p != "" && len(out.Projects) != 1 {
		return out, configs.Denied()
	}
	rows, err = tx.Query(ctx, `SELECT s.id,s.environment,s.service,p.id,p.name FROM projects.environment_services s
 JOIN projects.projects p ON (p.workspace_id,p.id)=(s.workspace_id,s.project_id)
 WHERE s.workspace_id=$1 AND (s.project_id=$2 OR ($2='' AND $3)) ORDER BY s.id FOR SHARE OF s`, w, p, write)
	if err != nil {
		return out, err
	}
	out.Targets, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (configs.Target, error) {
		var t configs.Target
		err := row.Scan(&t.ID, &t.Environment, &t.Service, &t.ProjectID, &t.ProjectName)
		return t, err
	})
	if err != nil {
		return out, err
	}
	out.Entries, err = entries(ctx, tx, w, p, p == "" && write)
	if err != nil {
		return out, err
	}
	rows, err = tx.Query(ctx, `SELECT `+fields+` FROM configs.changes WHERE workspace_id=$1 AND project_id=$2 AND state='pending' ORDER BY id DESC`, w, p)
	if err != nil {
		return out, err
	}
	out.Pending, err = pgx.CollectRows(rows, revision)
	return out, err
}

// List separates management credentials from the project Agent read model.
func (s *Store) List(ctx context.Context, a configs.Actor, p string) (configs.Index, error) {
	var out configs.Index
	err := pgdb.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		out, err = load(ctx, tx, a, p, false)
		if err != nil {
			return err
		}
		for i, t := range out.Targets {
			out.Targets[i], _ = configs.Resolve(t, out.Entries)
		}
		if out.CanManage && p != "" {
			out.Clients, err = clients(ctx, tx, a, p)
		}
		return err
	})
	return out, err
}

// History returns the most recent fifty published revisions of one override.
func (s *Store) History(ctx context.Context, a configs.Actor, e configs.Entry) ([]configs.Revision, error) {
	var out []configs.Revision
	err := pgdb.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := authorize(ctx, tx, a, e.ProjectID, false); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+fields+` FROM configs.changes WHERE workspace_id=$1 AND coalesce(project_id,'')=$2
  AND environment=$3 AND service_id=$4 AND name=$5 AND state='published' ORDER BY revision DESC LIMIT 50`, a.Workspace, e.ProjectID, e.Environment, e.ServiceID, e.Name)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, revision)
		return err
	})
	return out, err
}

func (s *Store) audit(ctx context.Context, tx pgx.Tx, a configs.Actor, action, target string) error {
	return s.Audit(ctx, tx, access.AuditEntry{WorkspaceID: a.Workspace, ActorID: a.User, TargetID: target, TargetType: "config", Action: "config." + action, Result: access.AuditResultSuccess, Details: map[string]any{"agentId": a.Agent}})
}
