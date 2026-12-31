package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const skillVersion = "1.0.0"

const bootstrapSkillMD = `---
name: solomast
description: Use when working in a SoloMast-managed software project or when the user asks about project memory, tasks, handoffs, specifications, synced docs, configuration center, local dev previews, environments, or SoloMast CLI/MCP operations. SoloMast is the user's self-hosted project, Agent, and device workbench. Always run ` + "`solomast skill`" + ` first for up-to-date workflow rules and current directory project binding. After conversation compaction, run ` + "`solomast skill`" + ` again.
metadata:
  version: "1.0.0"
  bootstrap: "true"
---

# solomast

Before working with SoloMast project memory, tasks, docs, configs, or local previews, run:

` + "```bash" + `
solomast skill
` + "```" + `

and follow its output. It prints the workflow guide matching the installed SoloMast CLI version along with the SoloMast project bound to the current working directory. Run it again after upgrading SoloMast or after conversation compaction.

Read the output directly; it ends with ` + "`[solomast:skill] end of guide`" + `.

## References

- [SoloMast MCP Fallback](references/mcp.md) — read when the ` + "`solomast`" + ` CLI is unavailable in a restricted sandbox or when using remote SoloMast MCP tools directly.
- [SoloMast CLI Reference](references/cli.md) — read when ` + "`solomast`" + ` is missing from ` + "`PATH`" + ` or when checking local device/preview commands.
`

const referenceMcpMD = `# SoloMast Remote MCP Guide

When the local ` + "`solomast`" + ` CLI is unavailable or blocked by a sandbox, use the remote SoloMast MCP tools directly:

1. **Discover project ID**: call ` + "`solomast_list_projects`" + ` and match the repository/workspace name.
2. **Load context first**: call ` + "`solomast_get_project_context`" + ` before editing code so prior decisions, open work items, and handoffs are respected.
3. **Track work without forms**:
   - Create/update tasks via ` + "`solomast_create_task`" + ` and ` + "`solomast_update_task`" + `.
   - Persist durable decisions and pitfalls via ` + "`solomast_record_memory`" + `.
   - Report milestones, blockers, and session handoffs via ` + "`solomast_report_progress`" + `.
4. **Docs, configs, iterations, environments**:
   - Docs: ` + "`solomast_read_documents`" + `, ` + "`solomast_save_document`" + `, ` + "`solomast_review_document`" + `.
   - Configs: always call ` + "`solomast_read_configs`" + ` before ` + "`solomast_change_config`" + `; preview first and never transmit plaintext secrets.
   - Iterations: call ` + "`solomast_read_iterations`" + ` before ` + "`solomast_save_iteration`" + ` / ` + "`solomast_save_milestone`" + `; record releases only after actual delivery.
   - Environments: ` + "`solomast_read_environments`" + `, ` + "`solomast_save_environment`" + `, ` + "`solomast_record_deployment`" + `.
`

const referenceCliMD = `# SoloMast CLI Quick Reference

- ` + "`solomast status`" + `: inspect configured primary panel, local host role, daemon status, and bound project for cwd.
- ` + "`solomast login --panel <url>`" + `: save the primary SoloMast panel URL.
- ` + "`solomast link --project <prj_...>`" + `: bind the current folder to a SoloMast project (shared with Desktop).
- ` + "`solomast docs sync`" + `: sync committed Git Markdown specs to SoloMast (auto-resolves bound project).
- ` + "`solomast config pull --out <dir>`" + `: pull service config snapshot locally.
- ` + "`solomast preview <port> [--ttl 2h]`" + ` / ` + "`preview ls`" + ` / ` + "`preview stop <id>`" + `: expose or stop a time-limited local development preview.
- ` + "`solomast device status|mode|pause|resume|unbind`" + `: control the local Go ` + "`solomast-device`" + ` service (works offline).
- ` + "`solomast agent detect`" + ` / ` + "`solomast agent sync`" + `: inspect or sync the official SoloMast skill across installed coding agents.
`

func canonicalSkillDir() (string, error) {
	if custom := strings.TrimSpace(os.Getenv("SOLOMAST_SKILL_DIR")); custom != "" {
		return custom, nil
	}
	if runtime.GOOS == "windows" {
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			return filepath.Join(localAppData, "SoloMast", "skill"), nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home: %w", err)
	}
	if xdgData := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdgData != "" {
		return filepath.Join(xdgData, "solomast", "skill"), nil
	}
	return filepath.Join(home, ".local", "share", "solomast", "skill"), nil
}

type agentSkillTarget struct {
	id         string
	parentDir  string
	skillsRoot string
}

func agentSkillTargets(home string) []agentSkillTarget {
	return []agentSkillTarget{
		{id: "codex", parentDir: filepath.Join(home, ".codex"), skillsRoot: filepath.Join(home, ".codex", "skills")},
		{id: "claude_code", parentDir: filepath.Join(home, ".claude"), skillsRoot: filepath.Join(home, ".claude", "skills")},
		{id: "gemini", parentDir: filepath.Join(home, ".gemini", "config"), skillsRoot: filepath.Join(home, ".gemini", "config", "skills")},
		{id: "antigravity", parentDir: filepath.Join(home, ".gemini", "antigravity-cli"), skillsRoot: filepath.Join(home, ".gemini", "antigravity-cli", "skills")},
		{id: "cursor", parentDir: filepath.Join(home, ".cursor"), skillsRoot: filepath.Join(home, ".cursor", "skills")},
	}
}

func writeCanonicalSkillFiles() (string, error) {
	dir, err := canonicalSkillDir()
	if err != nil {
		return "", err
	}
	refsDir := filepath.Join(dir, "references")
	if err := os.MkdirAll(refsDir, 0o750); err != nil {
		return "", err
	}
	files := map[string]string{
		filepath.Join(dir, "SKILL.md"):            bootstrapSkillMD,
		filepath.Join(refsDir, "mcp.md"):          referenceMcpMD,
		filepath.Join(refsDir, "cli.md"):          referenceCliMD,
		filepath.Join(dir, ".solomast-version"):   skillVersion + "\n",
	}
	for target, content := range files {
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil { //nolint:gosec // G306: Skill Markdown files are non-secret reference documentation.
			return "", err
		}
	}
	return dir, nil
}

func syncAgentSkills(out io.Writer) error {
	skillDir, err := writeCanonicalSkillFiles()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	linked := 0
	for _, target := range agentSkillTargets(home) {
		if _, err := os.Stat(target.parentDir); err != nil {
			continue
		}
		if err := os.MkdirAll(target.skillsRoot, 0o750); err != nil {
			return err
		}
		linkPath := filepath.Join(target.skillsRoot, "solomast")
		if info, err := os.Lstat(linkPath); err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				if existingDest, readErr := os.Readlink(linkPath); readErr == nil && existingDest == skillDir {
					linked++
					_, _ = fmt.Fprintf(out, "%-12s already linked -> %s\n", target.id, skillDir)
					continue
				}
				_ = os.Remove(linkPath)
			} else {
				// Preserve user-authored non-symlink directory with the same name.
				_, _ = fmt.Fprintf(out, "%-12s skipped (existing non-symlink directory at %s)\n", target.id, linkPath)
				continue
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}

		if err := os.Symlink(skillDir, linkPath); err != nil {
			return fmt.Errorf("link skill for %s: %w", target.id, err)
		}
		linked++
		_, _ = fmt.Fprintf(out, "%-12s linked -> %s\n", target.id, skillDir)
	}

	_, _ = fmt.Fprintf(out, "SoloMast skill v%s synced to %d detected agent(s) (source: %s)\n", skillVersion, linked, skillDir)
	return nil
}

func runSkill(out io.Writer) error {
	cfg, _ := readClientConnection()
	cwd, _ := os.Getwd()
	bound, _ := resolveBoundProject(cwd)

	_, _ = fmt.Fprintf(out, "# SoloMast Agent Guide (solomast %s · skill v%s)\n\n", version, skillVersion)
	_, _ = fmt.Fprintln(out, "## Local Context")
	if cfg.PanelURL != "" {
		_, _ = fmt.Fprintf(out, "- Primary Panel: %s\n", cfg.PanelURL)
	} else {
		_, _ = fmt.Fprintln(out, "- Primary Panel: not configured yet (connect via SoloMast Desktop or `solomast login --panel <url>`).")
	}
	if bound != nil {
		_, _ = fmt.Fprintf(out, "- Bound Project for Current Directory: **%s** (`%s`, root: `%s`)\n", bound.ProjectName, bound.ProjectID, bound.DirectoryPath)
		_, _ = fmt.Fprintf(out, "  - Use `projectId: %q` directly in SoloMast MCP tools without asking the user.\n", bound.ProjectID)
	} else {
		_, _ = fmt.Fprintln(out, "- Bound Project for Current Directory: none. Call `solomast_list_projects` to match this repo, or ask to bind via `solomast link --project <id>`.")
	}

	_, _ = fmt.Fprint(out, `
## Core Workflow Rules
1. **Read context before editing**: Call `+"`solomast_get_project_context`"+` for the bound project to inspect recent handoffs, decisions, and active work items before making changes.
2. **Track work automatically**: Maintain real tasks with `+"`solomast_create_task`"+` / `+"`solomast_update_task`"+`. Avoid creating noisy micro-tasks; keep one clear work item per deliverable.
3. **Record durable memory**: Persist architectural decisions, non-obvious root causes, and team conventions via `+"`solomast_record_memory`"+`.
4. **Always hand off cleanly**: Report progress, blockers, or session handoffs via `+"`solomast_report_progress`"+` (with repository-relative files and artifacts). Never ask the user to fill out a separate web form.
5. **Docs & Configs**:
   - After committing Git-tracked Markdown specifications, run `+"`solomast docs sync`"+` (auto-uses the bound project).
   - For runtime/service configs, always call `+"`solomast_read_configs`"+` before `+"`solomast_change_config`"+`, preview first, and distinguish pending approval from published changes.
6. **Local Development Previews**:
   - When the user asks to preview a local dev server on mobile or share a temporary link, run `+"`solomast preview <port> --ttl 2h`"+` (or check active ones with `+"`solomast preview ls`"+`).
7. **Iterations & Releases**:
   - Read `+"`solomast_read_iterations`"+` before calling `+"`solomast_save_iteration`"+` / `+"`solomast_save_milestone`"+`. Record acceptance or releases only after real verification.
8. **Security Non-Negotiables**:
   - Never write passwords, private keys, API tokens, or session cookies into project memory, tasks, documents, or progress reports.

[solomast:skill] end of guide
`)
	return nil
}
