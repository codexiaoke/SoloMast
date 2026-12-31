import type {
  AgentAdapterId,
  AgentMcpApplyResult,
  AgentMcpConfigureInput,
  AgentMcpPlan,
  DetectedAgent,
} from '@solomast/desktop-bridge';

import { ClaudeCodeAgentAdapter } from './adapters/claude-code';
import { CodexAgentAdapter } from './adapters/codex';
import { CursorAgentAdapter } from './adapters/cursor';
import { GeminiAgentAdapter } from './adapters/gemini';

/**
 * Pluggable adapter contract for external coding agents.
 * Adding a new agent (e.g. Windsurf, OpenCode) or future skill sync only requires
 * implementing this interface and registering the adapter below.
 */
export interface AgentAdapter {
  readonly id: AgentAdapterId;
  readonly label: string;
  detect(): Promise<DetectedAgent>;
  planMcp(input: AgentMcpConfigureInput): Promise<AgentMcpPlan>;
  applyMcp(input: AgentMcpConfigureInput): Promise<AgentMcpApplyResult>;
}

/** Central registry coordinating detection, diff planning, and safe updates for external agents. */
export class AgentAdapterRegistry {
  private readonly adapters = new Map<AgentAdapterId, AgentAdapter>();

  constructor(initialAdapters?: AgentAdapter[]) {
    const defaults = initialAdapters ?? [
      new CodexAgentAdapter(),
      new ClaudeCodeAgentAdapter(),
      new GeminiAgentAdapter(),
      new CursorAgentAdapter(),
    ];
    for (const adapter of defaults) {
      this.register(adapter);
    }
  }

  register(adapter: AgentAdapter): void {
    this.adapters.set(adapter.id, adapter);
  }

  get(id: AgentAdapterId): AgentAdapter {
    const adapter = this.adapters.get(id);
    if (!adapter) {
      throw new Error(`Unsupported agent adapter: ${id}`);
    }
    return adapter;
  }

  async detectAll(): Promise<DetectedAgent[]> {
    const results = await Promise.all(
      Array.from(this.adapters.values()).map((adapter) => adapter.detect()),
    );
    return results;
  }

  async planMcp(input: AgentMcpConfigureInput): Promise<AgentMcpPlan> {
    return this.get(input.adapterId).planMcp(input);
  }

  async applyMcp(input: AgentMcpConfigureInput): Promise<AgentMcpApplyResult> {
    return this.get(input.adapterId).applyMcp(input);
  }
}
