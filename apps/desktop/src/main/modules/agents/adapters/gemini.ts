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

/** Pluggable adapter managing Gemini CLI / Antigravity (~/.gemini/settings.json). */
export class GeminiAgentAdapter implements AgentAdapter {
  readonly id = 'gemini' as const;
  readonly label = 'Gemini';

  constructor(private readonly homeDir = homedir()) {}

  private get rootDir(): string {
    return join(this.homeDir, '.gemini');
  }

  private get configPath(): string {
    return join(this.rootDir, 'settings.json');
  }

  private get skillPath(): string {
    return join(this.homeDir, '.gemini', 'config', 'skills', 'solomast', 'SKILL.md');
  }

  private buildEntry(input: AgentMcpConfigureInput): Record<string, unknown> {
    const authValue =
      !input.useEnvVar && input.token ? `Bearer ${input.token}` : 'Bearer $SOLOMAST_AGENT_TOKEN';
    return {
      httpUrl: input.endpoint,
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
          mcpServers?: { solomast?: { httpUrl?: unknown; url?: unknown } };
        };
        const candidate = parsed.mcpServers?.solomast?.httpUrl ?? parsed.mcpServers?.solomast?.url;
        if (typeof candidate === 'string') {
          configuredEndpoint = candidate;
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
      notes: 'Uses ~/.gemini/settings.json mcpServers.solomast.',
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
          ? 'Updates mcpServers.solomast in ~/.gemini/settings.json.'
          : 'Gemini MCP configuration is already up to date.',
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
        summary: 'Gemini MCP configuration is already up to date.',
      };
    }
    const backupPath = await writeConfigWithBackup(this.configPath, next);
    return {
      adapterId: this.id,
      configPath: this.configPath,
      backupPath,
      applied: true,
      summary: 'Updated Gemini MCP configuration safely with backup.',
    };
  }
}
