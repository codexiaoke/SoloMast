import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { AgentsCenterPage } from '../features/agents';
import { rootRoute } from './__root';

const agentsSearchSchema = z.object({
  tab: z.enum(['agents', 'sessions', 'models', 'mcp']).optional().default('agents'),
});

/** Thin route for the Agent Work Center, Cloud Harness sessions, and Model Management hub. */
export const agentsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/agents',
  validateSearch: (search) => agentsSearchSchema.parse(search),
  component: function AgentsRoutePage() {
    const { tab } = agentsRoute.useSearch();
    return <AgentsCenterPage initialTab={tab} />;
  },
});
