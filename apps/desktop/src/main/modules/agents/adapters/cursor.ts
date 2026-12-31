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
import { upsertJsonMcpServer } from './claude-code';

/** Pluggable adapter managing Cursor (~/.cursor/mcp.json). */
export class CursorAgentAdapter implements AgentAdapter {
  readonly id = 'cursor' as const;
  readonly label = 'Cursor';

  constructor(private readonly homeDir = homedir()) {}

  private get rootDir(): string {
    return join(this.homeDir, '.cursor');
  }

  private get configPath(): string {
    return join(this.rootDir, 'mcp.json');
  }

  private get skillPath(): string {
    return join(this.rootDir, 'skills', 'solomast', 'SKILL.md');
  }

  private buildEntry(input: AgentMcpConfigureInput): Record<string, unknown> {
    const authValue =
      !input.useEnvVar && input.token
        ? `Bearer ${input.token}`
        : `Bearer \${env:SOLOMAST_AGENT_TOKEN}`;
    return {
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
      notes: 'Uses ~/.cursor/mcp.json mcpServers.solomast.',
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
          ? 'Updates mcpServers.solomast in ~/.cursor/mcp.json.'
          : 'Cursor MCP configuration is already up to date.',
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
        summary: 'Cursor MCP configuration is already up to date.',
      };
    }
    const backupPath = await writeConfigWithBackup(this.configPath, next);
    return {
      adapterId: this.id,
      configPath: this.configPath,
      backupPath,
      applied: true,
      summary: 'Updated Cursor MCP configuration safely with backup.',
    };
  }
}
