import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { InfrastructureHubPage } from '../features/infrastructure';
import { rootRoute } from './__root';

const infraSearchSchema = z.object({
  resource: z.string().optional(),
  appId: z.string().optional(),
  tab: z
    .enum([
      'apps',
      'runtimes',
      'frp',
      'sites',
      'domains',
      'certificates',
      'templates',
      'gateways',
      'topology',
      'drift',
    ])
    .optional()
    .default('apps'),
});

/** Thin route for App Store, websites/frp, topology, and configuration drift views. */
export const infrastructureRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/infrastructure',
  validateSearch: (search) => infraSearchSchema.parse(search),
  component: function InfrastructureRoutePage() {
    const { tab, resource, appId } = infrastructureRoute.useSearch();
    return <InfrastructureHubPage initialTab={tab} resource={resource} appId={appId} />;
  },
});
