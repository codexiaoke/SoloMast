import { createRoute } from '@tanstack/react-router';

import { LoginPage } from '../features/auth';
import { rootRoute } from './__root';

/** Thin route for the standalone HTTPS + TOTP login gate. */
export const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login',
  component: LoginPage,
});
