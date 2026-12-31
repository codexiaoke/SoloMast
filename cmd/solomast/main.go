// Command solomast provides the SoloMast CLI, local agent skill & MCP sync,
// device service control, and (in server builds) host maintenance commands.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
)

const version = "0.1.0-dev"

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "solomast: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, rawArgs []string) error {
	args, forceInteractive, forceNonInteractive := extractGlobalModeFlags(rawArgs)
	ioCtx := defaultCLIIO(forceInteractive, forceNonInteractive)
	return runWithIO(ctx, args, forceInteractive, ioCtx)
}

func runWithIO(ctx context.Context, args []string, explicitInteractive bool, ioCtx *cliIO) error {
	if len(args) == 0 {
		if ioCtx.interactive {
			return runInteractiveMenu(ctx, ioCtx)
		}
		printUsage(ioCtx.out)
		return nil
	}

	switch args[0] {
	case "help", "-h", "--help":
		printUsage(ioCtx.out)
		return nil
	case "version", "--version", "-v":
		_, _ = fmt.Fprintf(ioCtx.out, "solomast %s\n", version)
		return nil
	case "init", "setup":
		return runInit(ctx, args[1:], ioCtx)
	case "skill":
		return runSkill(ioCtx.out)
	case "status":
		return runStatus(ctx, ioCtx.out)
	case "login":
		return runLoginWithIO(ctx, args[1:], ioCtx)
	case "link":
		if len(args) == 1 && ioCtx.interactive {
			return runLinkInteractive(ioCtx)
		}
		return runLink(args[1:], ioCtx.out)
	case "mesh":
		return runMesh(ctx, args[1:], ioCtx.out)
	case "preview":
		if len(args) == 1 && ioCtx.interactive {
			return runPreviewInteractive(ctx, ioCtx)
		}
		return runPreview(ctx, args[1:], ioCtx.out)
	case "device":
		if len(args) == 1 && explicitInteractive && ioCtx.interactive {
			return runDeviceMenuInteractive(ctx, ioCtx)
		}
		return runDeviceWithIO(ctx, args[1:], ioCtx)
	case "agent":
		if explicitInteractive && ioCtx.interactive && (len(args) == 1 || (len(args) > 1 && args[1] == "sync")) {
			return runAgentSyncInteractive(ioCtx)
		}
		return runAgent(subArgs(args), ioCtx.out)
	case "git":
		return runGit(ctx, args[1:])
	case "apps":
		return runApps(args[1:], ioCtx.out)
	case "config":
		return runConfig(ctx, args[1:])
	case "docs":
		return runDocs(ctx, args[1:])
	case "migrate":
		return runMigrate(ctx, args[1:])
	default:
		printUsage(ioCtx.out)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func firstArg(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

func subArgs(args []string) []string {
	if len(args) <= 1 {
		return nil
	}
	return args[1:]
}

func printUsage(out io.Writer) {
	_, _ = fmt.Fprintln(out, "Usage: solomast [global flags] <command>")
	_, _ = fmt.Fprintln(out, "")
	_, _ = fmt.Fprintln(out, "Global flags:")
	_, _ = fmt.Fprintln(out, "  -i, --interactive         Force interactive prompts/wizard mode")
	_, _ = fmt.Fprintln(out, "  --non-interactive, -y     Disable all prompts (for scripts, CI, and Agents)")
	_, _ = fmt.Fprintln(out, "")
	_, _ = fmt.Fprintln(out, "Commands (run `solomast` with no args on a TTY to open the interactive menu):")
	_, _ = fmt.Fprintln(out, "  init                      Guided first-time setup (also supports --non-interactive flags)")
	_, _ = fmt.Fprintln(out, "  skill                     Print up-to-date SoloMast Agent guide & bound project")
	_, _ = fmt.Fprintln(out, "  status                    Show panel connection, host role, and bound project")
	_, _ = fmt.Fprintln(out, "  login [--panel <url>]     Probe & save primary panel (interactive TOFU or --fingerprint)")
	_, _ = fmt.Fprintln(out, "  link [--project <id>]     Bind current directory to a SoloMast project")
	_, _ = fmt.Fprintln(out, "  mesh request|inspect|join|ls|doctor|connect|disconnect  Manage EasyTier connections")
	_, _ = fmt.Fprintln(out, "  preview [<port>|ls|stop]  Manage local previews or publish with --publish")
	_, _ = fmt.Fprintln(out, "  device status|pair [--stdin]|mode|install|uninstall|start|stop|pause|resume|unbind")
	_, _ = fmt.Fprintln(out, "                            Control local solomast-device daemon & Linux systemd unit")
	_, _ = fmt.Fprintln(out, "  agent detect|sync         Inspect agents or sync Skill / MCP configs (-i for wizard)")
	_, _ = fmt.Fprintln(out, "  apps index <dir>          Validate and serialize an application catalog")
	_, _ = fmt.Fprintln(out, "  config pull --out <dir>   Download service files and variables")
	_, _ = fmt.Fprintln(out, "  docs sync [--project id]  Sync tracked Markdown from HEAD via MCP")
	_, _ = fmt.Fprintln(out, "  version                   Print SoloMast version")
	_, _ = fmt.Fprintln(out, "  git init|serve            Initialize or serve local Git storage")
	_, _ = fmt.Fprintln(out, "  migrate up|status         Apply or inspect panel PostgreSQL migrations (server build)")
}
