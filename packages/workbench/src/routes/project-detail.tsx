import { createRoute, Outlet } from '@tanstack/react-router';
import { z } from 'zod';
import { PROJECT_MODULE_SEGMENTS, type ProjectModuleKey } from '../core/project-space-types';
import * as projects from '../features/projects';
import { rootRoute } from './__root';

const projectLayoutRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/projects/$projectId',
  component: Outlet,
});
const optionalText = z.string().optional().catch(undefined);
function createProjectModuleRoute(moduleKey: ProjectModuleKey) {
  const segment = PROJECT_MODULE_SEGMENTS[moduleKey];
  const route = createRoute({
    getParentRoute: () => projectLayoutRoute,
    path: segment ? `/${segment}` : '/',
    validateSearch: z.object({
      agentView: z.enum(['access', 'deliveries']).optional().catch(undefined),
      history: optionalText,
      offset: z.coerce.number().int().min(0).max(1000000).optional().catch(undefined),
      item: optionalText,
      iteration: optionalText,
      plan: z.enum(['milestones', 'releases']).optional().catch(undefined),
      view: z.enum(['handoff', 'decision', 'archive', 'note']).optional().catch(undefined),
      record: optionalText,
    }),
    component: function ProjectModuleRoutePage() {
      const props = { ...projectLayoutRoute.useParams(), search: route.useSearch() };
      if (moduleKey === 'envs') return <projects.ProjectEnvironmentsPage {...props} />;
      if (moduleKey === 'iterations') return <projects.ProjectPlanPage {...props} />;
      return <projects.ProjectDetailPage {...props} initialTab={moduleKey} />;
    },
  });
  return route;
}
const positive = z.coerce.number().int().positive().max(2147483647).optional().catch(undefined);
const docTab = z.enum(['reviews', 'work', 'history', 'diff']).optional().catch(undefined);
const docsRoute = createRoute({
  getParentRoute: () => projectLayoutRoute,
  path: '/docs',
  validateSearch: z.object({ doc: optionalText, version: positive, line: positive, tab: docTab }),
  component: function DocumentsRoute() {
    const props = { ...projectLayoutRoute.useParams(), search: docsRoute.useSearch() };
    return <projects.ProjectDocumentsPage {...props} />;
  },
});
/** Keeps the document reader independent from unrelated project settings and mutations. */
export const projectDetailRoute = projectLayoutRoute.addChildren([
  createProjectModuleRoute('overview'),
  createProjectModuleRoute('work_items'),
  createProjectModuleRoute('memory'),
  docsRoute,
  createProjectModuleRoute('iterations'),
  createProjectModuleRoute('sources'),
  createProjectModuleRoute('agents'),
  createProjectModuleRoute('feedback'),
  createProjectModuleRoute('envs'),
  createProjectModuleRoute('settings'),
]);
