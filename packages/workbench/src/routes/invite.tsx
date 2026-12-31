import { createRoute } from '@tanstack/react-router';

import { InviteAcceptPage } from '../features/auth';
import { rootRoute } from './__root';

/** Public invitation acceptance route for onboarding collaborators into a team workspace. */
export const inviteRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/invite/$token',
  component: function InviteRoutePage() {
    const { token } = inviteRoute.useParams();
    return <InviteAcceptPage token={token} />;
  },
});
