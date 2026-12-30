import { createRoute } from '@tanstack/react-router';

import { ImportProjectsPage } from '../features/projects';
import { rootRoute } from './__root';

/** Thin route for existing project discovery, duplicate merging, and manual registration. */
export const projectsImportRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/projects/import',
  component: ImportProjectsPage,
});
