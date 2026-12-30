import { createRoute } from '@tanstack/react-router';

import { OverviewHomePage } from '../features/overview';
import { rootRoute } from './__root';

/** Thin index route delegating rendering to the cross-project overview feature page. */
export const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/',
  component: OverviewHomePage,
});
