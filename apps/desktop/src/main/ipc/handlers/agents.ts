import {
  AgentMcpConfigureInputSchema,
  DESKTOP_CHANNELS,
  EmptyInputSchema,
} from '@solomast/desktop-bridge';

import type { AgentAdapterRegistry } from '../../modules/agents/registry';
import { registerVerifiedIpc } from '../registry';

/** Registers IPC handlers for pluggable external coding agent detection and MCP updates. */
export function registerAgentHandlers(registry: AgentAdapterRegistry): void {
  registerVerifiedIpc(DESKTOP_CHANNELS.detectAgents, EmptyInputSchema, async () =>
    registry.detectAll(),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.planAgentMcp, AgentMcpConfigureInputSchema, async (input) =>
    registry.planMcp(input),
  );

  registerVerifiedIpc(DESKTOP_CHANNELS.applyAgentMcp, AgentMcpConfigureInputSchema, async (input) =>
    registry.applyMcp(input),
  );
}
