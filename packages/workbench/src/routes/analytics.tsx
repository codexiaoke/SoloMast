import { createRoute } from '@tanstack/react-router';

import { AnalyticsDashboardPage } from '../features/analytics';
import { rootRoute } from './__root';

export const analyticsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/analytics',
  component: AnalyticsDashboardPage,
});
