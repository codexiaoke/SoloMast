// Command solomast provides the SoloMast CLI, local stdio MCP server, and
// host-local maintenance and offline recovery commands.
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

const version = "0.1.0-dev"

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "solomast: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		printUsage()
		return nil
	}

	switch args[0] {
	case "version":
		fmt.Printf("solomast %s\n", version)
		return nil
	case "skill":
		return runSkill(os.Stdout)
	case "status":
		return runStatus(ctx, os.Stdout)
	case "login":
		return runLogin(args[1:], os.Stdout)
	case "link":
		return runLink(args[1:], os.Stdout)
	case "preview":
		return runPreview(ctx, args[1:], os.Stdout)
	case "device":
		return runDevice(ctx, args[1:], os.Stdout)
	case "agent":
		return runAgent(args[1:], os.Stdout)
	case "git":
		return runGit(ctx, args[1:])
	case "apps":
		return runApps(args[1:], os.Stdout)
	case "config":
		return runConfig(ctx, args[1:])
	case "docs":
		return runDocs(ctx, args[1:])
	case "migrate":
		return runMigrate(ctx, args[1:])
	default:
		printUsage()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runMigrate(ctx context.Context, args []string) error {
	if len(args) == 0 || (args[0] != "up" && args[0] != "status") {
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

	if args[0] == "up" {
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

func printUsage() {
	fmt.Println("Usage: solomast <command>")
	fmt.Println("  skill                     Print up-to-date SoloMast Agent guide & bound project")
	fmt.Println("  status                    Show panel connection, host role, and bound project")
	fmt.Println("  login --panel <url>       Save primary SoloMast panel address")
	fmt.Println("  link --project <id>       Bind current directory to a SoloMast project")
	fmt.Println("  preview <port>|ls|stop    Manage time-limited local development previews")
	fmt.Println("  device status|mode|pause|resume|unbind  Control local solomast-device daemon")
	fmt.Println("  agent detect|sync         Inspect agents or sync official SoloMast skill symlinks")
	fmt.Println("  apps index <dir>          Validate and serialize an application catalog")
	fmt.Println("  config pull --out <dir>   Download service files and variables")
	fmt.Println("  docs sync [--project id]  Sync tracked Markdown from HEAD via MCP")
	fmt.Println("  version                   Print SoloMast version")
	fmt.Println("  git init|serve            Initialize or serve local Git storage")
	fmt.Println("  migrate up|status         Apply or inspect panel PostgreSQL migrations")
}
