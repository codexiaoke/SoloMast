import { createRoute } from '@tanstack/react-router';
import { ReposPullsPage } from '../features/repos';
import { rootRoute } from './__root';

export const reposPullsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/repos/pulls',
  component: ReposPullsPage,
});
