import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { InfrastructureHubPage } from '../features/infrastructure';
import { rootRoute } from './__root';

const infraSearchSchema = z.object({
  tab: z
    .enum(['apps', 'runtimes', 'frp', 'domains', 'topology', 'drift'])
    .optional()
    .default('apps'),
});

/** Thin route for App Store, websites/frp, topology, and SSH config drift views. */
export const infrastructureRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/infrastructure',
  validateSearch: (search) => infraSearchSchema.parse(search),
  component: function InfrastructureRoutePage() {
    const { tab } = infrastructureRoute.useSearch();
    return <InfrastructureHubPage initialTab={tab} />;
  },
});
