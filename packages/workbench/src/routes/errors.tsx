import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { ErrorCenterPage } from '../features/errors';
import { rootRoute } from './__root';

const errorsSearchSchema = z.object({
  issueId: z.string().optional().catch(undefined),
});

/** Thin route for the application error tracking workbench. */
export const errorsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/errors',
  validateSearch: (search) => errorsSearchSchema.parse(search),
  component: function ErrorsRoutePage() {
    const { issueId } = errorsRoute.useSearch();
    return <ErrorCenterPage initialIssueId={issueId} />;
  },
});
