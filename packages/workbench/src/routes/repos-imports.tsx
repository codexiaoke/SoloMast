import { createRoute } from '@tanstack/react-router';
import { ReposImportsPage } from '../features/repos';
import { rootRoute } from './__root';

export const reposImportsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/repos/imports',
  component: ReposImportsPage,
});
