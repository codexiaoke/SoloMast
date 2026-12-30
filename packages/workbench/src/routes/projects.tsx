import { createRoute } from '@tanstack/react-router';

import { ProjectListPage } from '../features/projects';
import { rootRoute } from './__root';

/** Thin route for the workspace all-projects directory under the Projects L1 pillar. */
export const projectsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/projects',
  component: ProjectListPage,
});
