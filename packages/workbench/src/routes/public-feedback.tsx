import { createRoute } from '@tanstack/react-router';

import { PublicFeedbackPage } from '../features/feedback';
import { rootRoute } from './__root';

/** Thin frameless route for the anonymous public feedback submission and tracking portal. */
export const publicFeedbackRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/public/feedback/$projectSlug',
  component: function PublicFeedbackRoutePage() {
    const { projectSlug } = publicFeedbackRoute.useParams();
    return <PublicFeedbackPage projectSlug={projectSlug} />;
  },
});
