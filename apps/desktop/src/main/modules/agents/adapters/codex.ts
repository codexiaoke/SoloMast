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

/**
 * Replaces or appends the [mcp_servers.solomast] table inside a Codex config.toml
 * without touching unrelated user settings or comments.
 */
export function upsertCodexTomlSection(
  existing: string,
  endpoint: string,
  token: string | undefined,
  useEnvVar: boolean,
): string {
  const lines = ['[mcp_servers.solomast]', `url = ${JSON.stringify(endpoint)}`];
  if (!useEnvVar && token) {
    lines.push(`http_headers = { Authorization = ${JSON.stringify(`Bearer ${token}`)} }`);
  } else {
    lines.push('bearer_token_env_var = "SOLOMAST_AGENT_TOKEN"');
  }
  const block = lines.join('\n');

  const sectionPattern = /^\[mcp_servers\.solomast\][\s\S]*?(?=^\[|Z)/m;
  const trimmed = existing.trimEnd();
  if (!trimmed) {
    return `${block}\n`;
  }

  // Match [mcp_servers.solomast] up to the next top-level TOML section header or EOF.
  const regex = /(^\[mcp_servers\.solomast\]\r?\n(?:(?!^\[).*(?:\r?\n|$))*)/m;
  if (regex.test(existing) || sectionPattern.test(existing)) {
    const replaced = existing.replace(regex, `${block}\n`);
    return replaced.endsWith('\n') ? replaced : `${replaced}\n`;
  }

  return `${trimmed}\n\n${block}\n`;
}

function extractCodexEndpoint(content: string): string | null {
  const match = content.match(
    /^\[mcp_servers\.solomast\]\r?\n(?:(?!^\[)[\s\S])*?^\s*url\s*=\s*"([^"]+)"/m,
  );
  return match?.[1] ?? null;
}

/** Pluggable adapter managing Codex (~/.codex/config.toml & future skills dir). */
export class CodexAgentAdapter implements AgentAdapter {
  readonly id = 'codex' as const;
  readonly label = 'Codex';

  constructor(private readonly homeDir = homedir()) {}

  private get rootDir(): string {
    return join(this.homeDir, '.codex');
  }

  private get configPath(): string {
    return join(this.rootDir, 'config.toml');
  }

  private get skillPath(): string {
    return join(this.rootDir, 'skills', 'solomast', 'SKILL.md');
  }

  async detect(): Promise<DetectedAgent> {
    const [rootPresent, configContent, skillPresent, skillVersion] = await Promise.all([
      pathExists(this.rootDir),
      readOptionalFile(this.configPath),
      pathExists(this.skillPath),
      readSkillVersion(this.skillPath),
    ]);
    const configuredEndpoint = configContent ? extractCodexEndpoint(configContent) : null;
    return {
      id: this.id,
      label: this.label,
      installed: rootPresent || configContent !== null,
      configPath: this.configPath,
      mcpConfigured: Boolean(configuredEndpoint),
      configuredEndpoint,
      skillInstalled: skillPresent,
      skillVersion,
      notes: 'Uses ~/.codex/config.toml [mcp_servers.solomast].',
    };
  }

  async planMcp(input: AgentMcpConfigureInput): Promise<AgentMcpPlan> {
    const existing = (await readOptionalFile(this.configPath)) ?? '';
    const next = upsertCodexTomlSection(existing, input.endpoint, input.token, input.useEnvVar);
    return {
      adapterId: this.id,
      configPath: this.configPath,
      existed: existing.length > 0,
      changed: existing !== next,
      previewBefore: maskTokenForPreview(existing, input.token),
      previewAfter: maskTokenForPreview(next, input.token),
      summary:
        existing !== next
          ? 'Updates [mcp_servers.solomast] in ~/.codex/config.toml.'
          : 'Codex MCP configuration is already up to date.',
    };
  }

  async applyMcp(input: AgentMcpConfigureInput): Promise<AgentMcpApplyResult> {
    const existing = (await readOptionalFile(this.configPath)) ?? '';
    const next = upsertCodexTomlSection(existing, input.endpoint, input.token, input.useEnvVar);
    if (existing === next) {
      return {
        adapterId: this.id,
        configPath: this.configPath,
        backupPath: null,
        applied: false,
        summary: 'Codex MCP configuration is already up to date.',
      };
    }
    const backupPath = await writeConfigWithBackup(this.configPath, next);
    return {
      adapterId: this.id,
      configPath: this.configPath,
      backupPath,
      applied: true,
      summary: 'Updated Codex MCP configuration safely with backup.',
    };
  }
}
