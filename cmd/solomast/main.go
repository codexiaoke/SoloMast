// Command solomast provides the SoloMast CLI, local agent skill & MCP sync,
// device service control, and (in server builds) host maintenance commands.
package main

import (
	"context"
	"fmt"
	"os"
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
	case "version", "--version", "-v":
		fmt.Printf("solomast %s\n", version)
		return nil
	case "skill":
		return runSkill(os.Stdout)
	case "status":
		return runStatus(ctx, os.Stdout)
	case "login":
		return runLogin(ctx, args[1:], os.Stdout)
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

func printUsage() {
	fmt.Println("Usage: solomast <command>")
	fmt.Println("  skill                     Print up-to-date SoloMast Agent guide & bound project")
	fmt.Println("  status                    Show panel connection, host role, and bound project")
	fmt.Println("  login --panel <url>       Probe & save primary panel (supports TOFU self-signed certs)")
	fmt.Println("  link --project <id>       Bind current directory to a SoloMast project")
	fmt.Println("  preview <port>|ls|stop    Manage time-limited local development previews")
	fmt.Println("  device status|mode|install|uninstall|start|stop|pause|resume|unbind")
	fmt.Println("                            Control local solomast-device daemon & Linux systemd unit")
	fmt.Println("  agent detect|sync         Inspect agents or sync Skill / MCP configs")
	fmt.Println("  apps index <dir>          Validate and serialize an application catalog")
	fmt.Println("  config pull --out <dir>   Download service files and variables")
	fmt.Println("  docs sync [--project id]  Sync tracked Markdown from HEAD via MCP")
	fmt.Println("  version                   Print SoloMast version")
	fmt.Println("  git init|serve            Initialize or serve local Git storage")
	fmt.Println("  migrate up|status         Apply or inspect panel PostgreSQL migrations (server build)")
}
