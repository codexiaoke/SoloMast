import { homedir } from 'node:os';
import { join } from 'node:path';
import type {
  AgentMcpApplyResult,
  AgentMcpConfigureInput,
  AgentMcpPlan,
  DetectedAgent,
} from '@solomast/desktop-bridge';

import {
  maskTokenForPreview,
  pathExists,
  readOptionalFile,
  writeConfigWithBackup,
} from '../backup';
import type { AgentAdapter } from '../registry';
import { readSkillVersion } from '../skills';

/** Shared JSON mcpServers updater preserving all unrelated user keys. */
export function upsertJsonMcpServer(
  existing: string,
  entry: Record<string, unknown>,
): { next: string; previousEndpoint: string | null } {
  let root: Record<string, unknown> = {};
  if (existing.trim()) {
    const parsed: unknown = JSON.parse(existing);
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      throw new Error('Existing JSON configuration root must be an object.');
    }
    root = { ...(parsed as Record<string, unknown>) };
  }

  const existingServers =
    root.mcpServers && typeof root.mcpServers === 'object' && !Array.isArray(root.mcpServers)
      ? { ...(root.mcpServers as Record<string, unknown>) }
      : {};

  const prevSolomast = existingServers.solomast as { url?: unknown } | undefined;
  const previousEndpoint = typeof prevSolomast?.url === 'string' ? prevSolomast.url : null;

  existingServers.solomast = entry;
  root.mcpServers = existingServers;
  return {
    next: `${JSON.stringify(root, null, 2)}\n`,
    previousEndpoint,
  };
}

/** Pluggable adapter managing Claude Code (~/.claude.json & ~/.claude/skills/solomast). */
export class ClaudeCodeAgentAdapter implements AgentAdapter {
  readonly id = 'claude_code' as const;
  readonly label = 'Claude Code';

  constructor(private readonly homeDir = homedir()) {}

  private get rootDir(): string {
    return join(this.homeDir, '.claude');
  }

  private get configPath(): string {
    return join(this.homeDir, '.claude.json');
  }

  private get skillPath(): string {
    return join(this.rootDir, 'skills', 'solomast', 'SKILL.md');
  }

  private buildEntry(input: AgentMcpConfigureInput): Record<string, unknown> {
    const authValue =
      !input.useEnvVar && input.token ? `Bearer ${input.token}` : `Bearer \${SOLOMAST_AGENT_TOKEN}`;
    return {
      type: 'http',
      url: input.endpoint,
      headers: {
        Authorization: authValue,
      },
    };
  }

  async detect(): Promise<DetectedAgent> {
    const [rootPresent, configContent, skillPresent, skillVersion] = await Promise.all([
      pathExists(this.rootDir),
      readOptionalFile(this.configPath),
      pathExists(this.skillPath),
      readSkillVersion(this.skillPath),
    ]);

    let configuredEndpoint: string | null = null;
    if (configContent) {
      try {
        const parsed = JSON.parse(configContent) as {
          mcpServers?: { solomast?: { url?: unknown } };
        };
        if (typeof parsed.mcpServers?.solomast?.url === 'string') {
          configuredEndpoint = parsed.mcpServers.solomast.url;
        }
      } catch {
        configuredEndpoint = null;
      }
    }

    return {
      id: this.id,
      label: this.label,
      installed: rootPresent || configContent !== null,
      configPath: this.configPath,
      mcpConfigured: Boolean(configuredEndpoint),
      configuredEndpoint,
      skillInstalled: skillPresent,
      skillVersion,
      notes: 'Uses ~/.claude.json mcpServers.solomast.',
    };
  }

  async planMcp(input: AgentMcpConfigureInput): Promise<AgentMcpPlan> {
    const existing = (await readOptionalFile(this.configPath)) ?? '';
    const { next } = upsertJsonMcpServer(existing, this.buildEntry(input));
    return {
      adapterId: this.id,
      configPath: this.configPath,
      existed: existing.length > 0,
      changed: existing !== next,
      previewBefore: maskTokenForPreview(existing, input.token),
      previewAfter: maskTokenForPreview(next, input.token),
      summary:
        existing !== next
          ? 'Updates mcpServers.solomast in ~/.claude.json.'
          : 'Claude Code MCP configuration is already up to date.',
    };
  }

  async applyMcp(input: AgentMcpConfigureInput): Promise<AgentMcpApplyResult> {
    const existing = (await readOptionalFile(this.configPath)) ?? '';
    const { next } = upsertJsonMcpServer(existing, this.buildEntry(input));
    if (existing === next) {
      return {
        adapterId: this.id,
        configPath: this.configPath,
        backupPath: null,
        applied: false,
        summary: 'Claude Code MCP configuration is already up to date.',
      };
    }
    const backupPath = await writeConfigWithBackup(this.configPath, next);
    return {
      adapterId: this.id,
      configPath: this.configPath,
      backupPath,
      applied: true,
      summary: 'Updated Claude Code MCP configuration safely with backup.',
    };
  }
}
