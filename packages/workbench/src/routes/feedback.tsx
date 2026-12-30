import { createRoute } from '@tanstack/react-router';

import { FeedbackInboxPage } from '../features/feedback';
import { rootRoute } from './__root';

/** Thin route for the console user feedback inbox. */
export const feedbackRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/feedback',
  component: FeedbackInboxPage,
});
