import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { ObservabilityHubPage } from '../features/observability';
import { rootRoute } from './__root';

const observabilitySearchSchema = z.object({
  host: z.string().optional(),
  window: z.enum(['15m', '1h', '6h', '24h', '7d']).optional(),
  tab: z.enum(['metrics', 'logs', 'backups']).optional().default('metrics'),
});

/** Thin route for host monitoring, on-demand redacted logs, and backups/restore points. */
export const observabilityRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/observability',
  validateSearch: (search) => observabilitySearchSchema.parse(search),
  component: function ObservabilityRoutePage() {
    const { tab, host, window } = observabilityRoute.useSearch();
    return <ObservabilityHubPage initialTab={tab} host={host} window={window} />;
  },
});
