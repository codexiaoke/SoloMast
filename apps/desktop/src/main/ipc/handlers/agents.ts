import {
  AgentMcpConfigureInputSchema,
  DESKTOP_CHANNELS,
  EmptyInputSchema,
  RemoveSkillInputSchema,
} from '@solomast/desktop-bridge';

import type { AgentAdapterRegistry } from '../../modules/agents/registry';
import type { AgentSkillManager } from '../../modules/agents/skills';
import { registerVerifiedIpc } from '../registry';

/** Registers IPC handlers for pluggable external coding agent MCP and auto-linked skills. */
export function registerAgentHandlers(
  registry: AgentAdapterRegistry,
  skills: AgentSkillManager,
): void {
  registerVerifiedIpc(DESKTOP_CHANNELS.detectAgents, EmptyInputSchema, async () =>
    registry.detectAll(),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.planAgentMcp, AgentMcpConfigureInputSchema, async (input) =>
    registry.planMcp(input),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.applyAgentMcp, AgentMcpConfigureInputSchema, async (input) =>
    registry.applyMcp(input),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.getSkillStatus, EmptyInputSchema, async () =>
    skills.getStatus(),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.syncSkills, EmptyInputSchema, async () => skills.syncAll());

  registerVerifiedIpc(DESKTOP_CHANNELS.removeSkill, RemoveSkillInputSchema, async (input) =>
    skills.removeForTarget(input.targetId),
  );
}
