import { createRoute } from '@tanstack/react-router';
import { overviewSearch, ReposOverviewPage } from '../features/repos';
import { rootRoute } from './__root';

export const reposRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/repos',
  validateSearch: overviewSearch,
  component: function Repos() {
    return <ReposOverviewPage search={reposRoute.useSearch()} />;
  },
});
