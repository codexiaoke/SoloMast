import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { PublicFeedbackPage } from '../features/feedback';
import { rootRoute } from './__root';

const publicFeedbackSearchSchema = z.object({
  token: z.string().optional(),
  tab: z.enum(['board', 'submit', 'track']).optional(),
});

/** Thin frameless route for the anonymous public feedback submission and tracking portal. */
export const publicFeedbackRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/public/feedback/$projectSlug',
  validateSearch: (search) => publicFeedbackSearchSchema.parse(search),
  component: function PublicFeedbackRoutePage() {
    const { projectSlug } = publicFeedbackRoute.useParams();
    const { token, tab } = publicFeedbackRoute.useSearch();
    return <PublicFeedbackPage projectSlug={projectSlug} initialToken={token} initialTab={tab} />;
  },
});
