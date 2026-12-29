// Package pgdb manages PostgreSQL 17 connection pools, short transaction helpers,
// and isolated per-test schema provisioning for integration tests.
package pgdb

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"solomast/internal/migrations"
)

const (
	defaultMaxConns        = 15
	defaultMinConns        = 1
	defaultMaxConnLifetime = 30 * time.Minute
	defaultConnectTimeout  = 5 * time.Second
)

// Open creates a bounded pgxpool.Pool and verifies connectivity with Ping.
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = defaultMaxConns
	cfg.MinConns = defaultMinConns
	cfg.MaxConnLifetime = defaultMaxConnLifetime

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, defaultConnectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// OpenStdDB adapts a pgxpool.Pool to *sql.DB for Goose migrations.
func OpenStdDB(pool *pgxpool.Pool) *sql.DB {
	return stdlib.OpenDBFromPool(pool)
}

// InTx executes fn inside a PostgreSQL transaction, committing on nil error and
// rolling back on any error or panic.
func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, fn)
}

// OpenTestPool provisions an isolated PostgreSQL schema inside the database
// configured by SOLOMAST_TEST_DATABASE_URL, runs embedded migrations, and drops
// the schema automatically when the test ends.
func OpenTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	if testing.Short() {
		t.Skip("skipping PostgreSQL integration test in -short mode")
	}
	dsn := strings.TrimSpace(os.Getenv("SOLOMAST_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("skipping PostgreSQL integration test: SOLOMAST_TEST_DATABASE_URL not set")
	}

	ctx := t.Context()
	adminPool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open test admin pool: %v", err)
	}
	t.Cleanup(adminPool.Close)

	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		t.Fatalf("create isolated test schema %q: %v", schema, err)
	}
	t.Cleanup(func() {
		dropCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = adminPool.Exec(dropCtx, "DROP SCHEMA IF EXISTS "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
	})

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse test dsn: %v", err)
	}
	// Pin search_path to the isolated schema so parallel integration tests never collide.
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open scoped test pool: %v", err)
	}
	t.Cleanup(pool.Close)

	stdDB := OpenStdDB(pool)
	t.Cleanup(func() { _ = stdDB.Close() })

	if err := migrations.Up(ctx, stdDB); err != nil {
		t.Fatalf("apply test migrations in schema %q: %v", schema, err)
	}
	if _, err := migrations.UpRiver(ctx, pool); err != nil {
		t.Fatalf("apply river migrations in schema %q: %v", schema, err)
	}
	return pool
}
