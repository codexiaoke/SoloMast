package pgdb_test

import (
	"testing"

	"solomast/internal/migrations"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

func TestOpenTestPoolAndMigrations(t *testing.T) {
	t.Parallel()

	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()

	stdDB := pgdb.OpenStdDB(pool)
	t.Cleanup(func() { _ = stdDB.Close() })

	ver, err := migrations.CurrentVersion(ctx, stdDB)
	if err != nil {
		t.Fatalf("CurrentVersion: %v", err)
	}
	if ver < 1 {
		t.Fatalf("expected migration version >= 1, got %d", ver)
	}

	// Verify the core workspaces table accepts TypeID primary keys in access schema.
	wsID := id.NewWorkspace()
	if _, err := pool.Exec(ctx,
		`INSERT INTO access.workspaces (id, slug, name, kind) VALUES ($1, $2, $3, $4)`,
		wsID.String(), "personal-test", "Personal", "personal",
	); err != nil {
		t.Fatalf("insert workspace: %v", err)
	}

	var gotName string
	if err := pool.QueryRow(ctx, `SELECT name FROM access.workspaces WHERE id = $1`, wsID.String()).Scan(&gotName); err != nil {
		t.Fatalf("select workspace: %v", err)
	}
	if gotName != "Personal" {
		t.Fatalf("got workspace name %q, want %q", gotName, "Personal")
	}

	// Verify public schema holds zero business tables (only goose_db_version).
	var publicBusinessTables int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM information_schema.tables
		WHERE table_schema = 'public' AND table_name <> 'goose_db_version'
	`).Scan(&publicBusinessTables); err != nil {
		t.Fatalf("count public tables: %v", err)
	}
	if publicBusinessTables != 0 {
		t.Fatalf("expected 0 non-migration tables in public schema, got %d", publicBusinessTables)
	}
}

func TestM1ASchemaConstraints(t *testing.T) {
	t.Parallel()

	pool := pgdb.OpenTestPool(t)
	ctx := t.Context()

	stdDB := pgdb.OpenStdDB(pool)
	t.Cleanup(func() { _ = stdDB.Close() })

	ver, err := migrations.CurrentVersion(ctx, stdDB)
	if err != nil {
		t.Fatalf("CurrentVersion: %v", err)
	}
	if ver < 2 {
		t.Fatalf("expected migration version >= 2, got %d", ver)
	}

	wsA := id.NewWorkspace()
	wsB := id.NewWorkspace()
	usr := id.NewUser()

	if _, err := pool.Exec(ctx,
		`INSERT INTO access.workspaces (id, slug, name, kind) VALUES ($1, 'ws-a', 'Workspace A', 'personal'), ($2, 'ws-b', 'Workspace B', 'team')`,
		wsA.String(), wsB.String(),
	); err != nil {
		t.Fatalf("insert workspaces: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO access.users (id, username, display_name, password_hash, role) VALUES ($1, 'admin', 'Admin', 'hash', 'super_admin')`,
		usr.String(),
	); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	// Singleton system_settings must reject a second row or id != 1.
	if _, err := pool.Exec(ctx,
		`INSERT INTO access.system_settings (id, admin_entry_path, bootstrapped_at, bootstrapped_by, default_workspace_id)
		 VALUES (1, 'secret-entry', NOW(), $1, $2)`,
		usr.String(), wsA.String(),
	); err != nil {
		t.Fatalf("insert system_settings: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO access.system_settings (id, admin_entry_path) VALUES (1, 'duplicate')`,
	); err == nil {
		t.Fatalf("expected duplicate system_settings insert to fail")
	}

	// Create an idea in workspace A and convert it to a project in workspace A.
	ideaA := id.NewIdea()
	if _, err := pool.Exec(ctx,
		`INSERT INTO projects.ideas (id, workspace_id, title, created_by) VALUES ($1, $2, 'First idea', $3)`,
		ideaA.String(), wsA.String(), usr.String(),
	); err != nil {
		t.Fatalf("insert idea: %v", err)
	}

	prjA1 := id.NewProject()
	if _, err := pool.Exec(ctx,
		`INSERT INTO projects.projects (id, workspace_id, name, slug, source_idea_id, created_by)
		 VALUES ($1, $2, 'Project A1', 'project-a1', $3, $4)`,
		prjA1.String(), wsA.String(), ideaA.String(), usr.String(),
	); err != nil {
		t.Fatalf("insert project from idea: %v", err)
	}

	// Partial unique index must prevent creating a second project from the same idea.
	prjA2 := id.NewProject()
	if _, err := pool.Exec(ctx,
		`INSERT INTO projects.projects (id, workspace_id, name, slug, source_idea_id, created_by)
		 VALUES ($1, $2, 'Project A2', 'project-a2', $3, $4)`,
		prjA2.String(), wsA.String(), ideaA.String(), usr.String(),
	); err == nil {
		t.Fatalf("expected duplicate project for same source_idea_id to fail")
	}

	// Multiple standalone projects (source_idea_id IS NULL) in the same workspace must succeed.
	for i, slug := range []string{"standalone-1", "standalone-2"} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO projects.projects (id, workspace_id, name, slug, created_by)
			 VALUES ($1, $2, $3, $4, $5)`,
			id.NewProject().String(), wsA.String(), slug, slug, usr.String(),
		); err != nil {
			t.Fatalf("insert standalone project %d: %v", i, err)
		}
	}

	// Composite FK must reject linking an idea in workspace A to a project in workspace B.
	prjB := id.NewProject()
	if _, err := pool.Exec(ctx,
		`INSERT INTO projects.projects (id, workspace_id, name, slug, created_by)
		 VALUES ($1, $2, 'Project B', 'project-b', $3)`,
		prjB.String(), wsB.String(), usr.String(),
	); err != nil {
		t.Fatalf("insert project in workspace B: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`UPDATE projects.ideas SET project_id = $1 WHERE workspace_id = $2 AND id = $3`,
		prjB.String(), wsA.String(), ideaA.String(),
	); err == nil {
		t.Fatalf("expected cross-workspace idea->project link to fail FK constraint")
	}
}
