import { createRoute } from '@tanstack/react-router';

import { ReposCenterPage } from '../features/projects';
import { rootRoute } from './__root';

/** Thin route for the Git repositories, PR reviews, and mirror sync page. */
export const reposRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/repos',
  component: ReposCenterPage,
});
