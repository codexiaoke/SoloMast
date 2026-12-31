import { createRoute } from '@tanstack/react-router';

import { DistributionCenterPage } from '../features/releases';
import { rootRoute } from './__root';

/** Software artifact distribution and multi-channel auto-update center route. */
export const releasesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/releases',
  component: DistributionCenterPage,
});
