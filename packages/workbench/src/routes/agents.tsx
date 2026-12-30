import { createRoute, Navigate } from '@tanstack/react-router';
import { z } from 'zod';

import { AgentsCenterPage } from '../features/agents';
import { rootRoute } from './__root';

const agentsSearchSchema = z.object({
  tab: z.enum(['agents', 'sessions', 'models', 'mcp']).optional().default('models'),
});

/** Thin route for platform models and Harness sessions. */
export const agentsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/agents',
  validateSearch: (search) => agentsSearchSchema.parse(search),
  component: function AgentsRoutePage() {
    const { tab } = agentsRoute.useSearch();
    if (tab === 'agents' || tab === 'mcp') return <Navigate to="/projects" replace />;
    return <AgentsCenterPage initialTab={tab} />;
  },
});
