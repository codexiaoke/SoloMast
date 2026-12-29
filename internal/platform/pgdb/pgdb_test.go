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

	// Verify the core workspaces table accepts TypeID primary keys.
	wsID := id.NewWorkspace()
	if _, err := pool.Exec(ctx,
		`INSERT INTO workspaces (id, slug, name, kind) VALUES ($1, $2, $3, $4)`,
		wsID.String(), "personal-test", "Personal", "personal",
	); err != nil {
		t.Fatalf("insert workspace: %v", err)
	}

	var gotName string
	if err := pool.QueryRow(ctx, `SELECT name FROM workspaces WHERE id = $1`, wsID.String()).Scan(&gotName); err != nil {
		t.Fatalf("select workspace: %v", err)
	}
	if gotName != "Personal" {
		t.Fatalf("got workspace name %q, want %q", gotName, "Personal")
	}
}
