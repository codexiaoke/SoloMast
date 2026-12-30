import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { ProjectDetailPage } from '../features/projects';
import { rootRoute } from './__root';

const projectDetailSearchSchema = z.object({
  tab: z.enum(['handover', 'tasks', 'agents', 'envs']).optional().default('handover'),
});

/** Thin parameterized route delegating rendering to ProjectDetailPage. */
export const projectDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/projects/$projectId',
  validateSearch: (search) => projectDetailSearchSchema.parse(search),
  component: function ProjectDetailRoutePage() {
    const { projectId } = projectDetailRoute.useParams();
    const { tab } = projectDetailRoute.useSearch();
    return <ProjectDetailPage projectId={projectId} initialTab={tab} />;
  },
});
