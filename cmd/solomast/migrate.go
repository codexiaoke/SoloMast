//go:build !clientonly

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"solomast/internal/migrations"
	"solomast/internal/platform/pgdb"
)

func runMigrate(ctx context.Context, args []string) error {
	action := firstArg(args)
	if action != "up" && action != "status" {
		return errors.New("usage: solomast migrate [up|status]")
	}
	dsn := strings.TrimSpace(os.Getenv("SOLOMAST_DATABASE_URL"))
	if dsn == "" {
		return errors.New("SOLOMAST_DATABASE_URL is required")
	}

	pool, err := pgdb.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer pool.Close()

	stdDB := pgdb.OpenStdDB(pool)
	defer func() { _ = stdDB.Close() }()

	if action == "up" {
		if err := migrations.Up(ctx, stdDB); err != nil {
			return err
		}
		riverVer, err := migrations.UpRiver(ctx, pool)
		if err != nil {
			return err
		}
		ver, err := migrations.CurrentVersion(ctx, stdDB)
		if err != nil {
			return err
		}
		fmt.Printf("migrations applied; current version: %d (river latest applied: %d)\n", ver, riverVer)
		return nil
	}

	ver, err := migrations.CurrentVersion(ctx, stdDB)
	if err != nil {
		return err
	}
	fmt.Printf("current migration version: %d\n", ver)
	return nil
}
