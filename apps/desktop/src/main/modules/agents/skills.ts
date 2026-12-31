import { lstat, mkdir, readlink, rm, symlink, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { join } from 'node:path';
import type { RemoveSkillInput, SkillSyncStatus } from '@solomast/desktop-bridge';

import { pathExists, readOptionalFile } from './backup';

export const SOLOMAST_SKILL_VERSION = '1.0.0';

export const SOLOMAST_BOOTSTRAP_SKILL_MD = `---
name: solomast
description: Use when working in a SoloMast-managed software project or when the user asks about project memory, tasks, handoffs, specifications, synced docs, configuration center, local dev previews, environments, or SoloMast CLI/MCP operations. SoloMast is the user's self-hosted project, Agent, and device workbench. Always run \`solomast skill\` first for up-to-date workflow rules and current directory project binding. After conversation compaction, run \`solomast skill\` again.
metadata:
  version: "${SOLOMAST_SKILL_VERSION}"
  bootstrap: "true"
---

# solomast

Before working with SoloMast project memory, tasks, docs, configs, or local previews, run:

\`\`\`bash
solomast skill
\`\`\`

and follow its output. It prints the workflow guide matching the installed SoloMast CLI version along with the SoloMast project bound to the current working directory. Run it again after upgrading SoloMast or after conversation compaction.

Read the output directly; it ends with \`[solomast:skill] end of guide\`.

## References

- [SoloMast MCP Fallback](references/mcp.md) — read when the \`solomast\` CLI is unavailable in a restricted sandbox or when using remote SoloMast MCP tools directly.
- [SoloMast CLI Reference](references/cli.md) — read when \`solomast\` is missing from \`PATH\` or when checking local device/preview commands.
`;

const REFERENCE_MCP_MD = `# SoloMast Remote MCP Guide

When the local \`solomast\` CLI is unavailable or blocked by a sandbox, use the remote SoloMast MCP tools directly:

1. **Discover project ID**: call \`solomast_list_projects\` and match the repository/workspace name.
2. **Load context first**: call \`solomast_get_project_context\` before editing code so prior decisions, open work items, and handoffs are respected.
3. **Track work without forms**:
   - Create/update tasks via \`solomast_create_task\` and \`solomast_update_task\`.
   - Persist durable decisions and pitfalls via \`solomast_record_memory\`.
   - Report milestones, blockers, and session handoffs via \`solomast_report_progress\`.
4. **Docs, configs, iterations, environments**:
   - Docs: \`solomast_read_documents\`, \`solomast_save_document\`, \`solomast_review_document\`.
   - Configs: always call \`solomast_read_configs\` before \`solomast_change_config\`; preview first and never transmit plaintext secrets.
   - Iterations: call \`solomast_read_iterations\` before \`solomast_save_iteration\` / \`solomast_save_milestone\`; record releases only after actual delivery.
   - Environments: \`solomast_read_environments\`, \`solomast_save_environment\`, \`solomast_record_deployment\`.
`;

const REFERENCE_CLI_MD = `# SoloMast CLI Quick Reference

- \`solomast status\`: inspect configured primary panel, local host role, daemon status, and bound project for cwd.
- \`solomast login --panel <url>\`: save the primary SoloMast panel URL.
- \`solomast link --project <prj_...>\`: bind the current folder to a SoloMast project (shared with Desktop).
- \`solomast docs sync\`: sync committed Git Markdown specs to SoloMast (auto-resolves bound project).
- \`solomast config pull --out <dir>\`: pull service config snapshot locally.
- \`solomast preview <port> [--ttl 2h]\` / \`preview ls\` / \`preview stop <id>\`: expose or stop a time-limited local development preview.
- \`solomast device status|mode|pause|resume|unbind\`: control the local Go \`solomast-device\` service (works offline).
- \`solomast agent detect\` / \`solomast agent sync\`: inspect or sync the official SoloMast skill across installed coding agents.
`;

interface SkillLinkTarget {
  id: RemoveSkillInput['targetId'];
  label: string;
  parentDir: string;
  skillsRoot: string;
}

/**
 * Manages the single canonical SoloMast bootstrap skill directory and automatically
 * symlinks it into every detected local coding agent (mirroring ego-lite's zero-friction UX).
 */
export class AgentSkillManager {
  constructor(
    private readonly homeDir = homedir(),
    private readonly customCanonicalDir?: string,
  ) {}

  getCanonicalDir(): string {
    if (this.customCanonicalDir) {
      return this.customCanonicalDir;
    }
    if (process.env.SOLOMAST_SKILL_DIR) {
      return process.env.SOLOMAST_SKILL_DIR;
    }
    if (process.platform === 'win32') {
      const localAppData = process.env.LOCALAPPDATA || join(this.homeDir, 'AppData', 'Local');
      return join(localAppData, 'SoloMast', 'skill');
    }
    const xdgData = process.env.XDG_DATA_HOME || join(this.homeDir, '.local', 'share');
    return join(xdgData, 'solomast', 'skill');
  }

  private getTargets(): SkillLinkTarget[] {
    return [
      {
        id: 'codex',
        label: 'Codex',
        parentDir: join(this.homeDir, '.codex'),
        skillsRoot: join(this.homeDir, '.codex', 'skills'),
      },
      {
        id: 'claude_code',
        label: 'Claude Code',
        parentDir: join(this.homeDir, '.claude'),
        skillsRoot: join(this.homeDir, '.claude', 'skills'),
      },
      {
        id: 'gemini',
        label: 'Gemini',
        parentDir: join(this.homeDir, '.gemini', 'config'),
        skillsRoot: join(this.homeDir, '.gemini', 'config', 'skills'),
      },
      {
        id: 'antigravity',
        label: 'Antigravity',
        parentDir: join(this.homeDir, '.gemini', 'antigravity-cli'),
        skillsRoot: join(this.homeDir, '.gemini', 'antigravity-cli', 'skills'),
      },
      {
        id: 'cursor',
        label: 'Cursor',
        parentDir: join(this.homeDir, '.cursor'),
        skillsRoot: join(this.homeDir, '.cursor', 'skills'),
      },
    ];
  }

  /**
   * Writes the canonical bootstrap skill files and links every already-installed
   * agent directory without creating root folders for uninstalled agents.
   */
  async syncAll(): Promise<SkillSyncStatus> {
    const canonicalDir = this.getCanonicalDir();
    const refsDir = join(canonicalDir, 'references');
    await mkdir(refsDir, { recursive: true, mode: 0o755 });

    await Promise.all([
      writeFile(join(canonicalDir, 'SKILL.md'), SOLOMAST_BOOTSTRAP_SKILL_MD, 'utf8'),
      writeFile(join(refsDir, 'mcp.md'), REFERENCE_MCP_MD, 'utf8'),
      writeFile(join(refsDir, 'cli.md'), REFERENCE_CLI_MD, 'utf8'),
      writeFile(join(canonicalDir, '.solomast-version'), `${SOLOMAST_SKILL_VERSION}\n`, 'utf8'),
    ]);

    const linkType = process.platform === 'win32' ? 'junction' : 'dir';
    for (const target of this.getTargets()) {
      if (!(await pathExists(target.parentDir))) {
        continue;
      }
      await mkdir(target.skillsRoot, { recursive: true, mode: 0o755 });
      const linkPath = join(target.skillsRoot, 'solomast');

      try {
        const stat = await lstat(linkPath);
        if (stat.isSymbolicLink()) {
          const dest = await readlink(linkPath);
          if (dest === canonicalDir) {
            continue;
          }
          await rm(linkPath, { force: true });
        } else {
          // Never overwrite a non-symlink directory authored manually by the user.
          continue;
        }
      } catch {
        // Not linked yet.
      }

      await symlink(canonicalDir, linkPath, linkType);
    }

    return this.getStatus();
  }

  async getStatus(): Promise<SkillSyncStatus> {
    const canonicalDir = this.getCanonicalDir();
    const linkedTargets = await Promise.all(
      this.getTargets().map(async (target) => {
        const installed = await pathExists(target.parentDir);
        const linkPath = join(target.skillsRoot, 'solomast');
        const linked = installed && (await pathExists(join(linkPath, 'SKILL.md')));
        return {
          id: target.id,
          label: target.label,
          installed,
          linked,
          linkPath,
        };
      }),
    );

    const storedVersion =
      (await readOptionalFile(join(canonicalDir, '.solomast-version')))?.trim() ||
      SOLOMAST_SKILL_VERSION;

    return {
      version: storedVersion,
      canonicalDir,
      linkedTargets,
      bootstrapMarkdown: SOLOMAST_BOOTSTRAP_SKILL_MD,
    };
  }

  async removeForTarget(targetId: RemoveSkillInput['targetId']): Promise<SkillSyncStatus> {
    const target = this.getTargets().find((item) => item.id === targetId);
    if (!target) {
      return this.getStatus();
    }
    const linkPath = join(target.skillsRoot, 'solomast');
    try {
      const stat = await lstat(linkPath);
      // Only remove managed symlinks; never delete hand-authored directories.
      if (stat.isSymbolicLink()) {
        await rm(linkPath, { force: true });
      }
    } catch {
      // Already absent.
    }
    return this.getStatus();
  }
}

/** Reads the installed SoloMast skill version next to a detected SKILL.md path. */
export async function readSkillVersion(skillMdPath: string): Promise<string | null> {
  const versionPath = join(skillMdPath, '..', '.solomast-version');
  const raw = await readOptionalFile(versionPath);
  return raw ? raw.trim() : null;
}
