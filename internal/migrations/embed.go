// Package migrations embeds and applies ordered Goose SQL migrations for the
// dedicated SoloMast panel PostgreSQL 17 database.
package migrations

import (
	"context"
	"database/sql"
	"embed"
	"fmt"

	"github.com/pressly/goose/v3"
)

// FS holds all ordered SQL migration files embedded into the maintenance binary.
//
//go:embed *.sql
var FS embed.FS

// Up applies all pending SQL migrations against db using a scoped Goose provider.
func Up(ctx context.Context, db *sql.DB) error {
	provider, err := goose.NewProvider(goose.DialectPostgres, db, FS)
	if err != nil {
		return fmt.Errorf("create goose provider: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// CurrentVersion returns the highest applied migration version on db.
func CurrentVersion(ctx context.Context, db *sql.DB) (int64, error) {
	provider, err := goose.NewProvider(goose.DialectPostgres, db, FS)
	if err != nil {
		return 0, fmt.Errorf("create goose provider: %w", err)
	}
	ver, err := provider.GetDBVersion(ctx)
	if err != nil {
		return 0, fmt.Errorf("read migration version: %w", err)
	}
	return ver, nil
}
