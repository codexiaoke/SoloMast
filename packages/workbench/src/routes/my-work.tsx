import { createRoute } from '@tanstack/react-router';

import { MyWorkPage } from '../features/overview';
import { rootRoute } from './__root';

/** Thin route for the personal work inbox and daily schedule page. */
export const myWorkRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/my-work',
  component: MyWorkPage,
});
