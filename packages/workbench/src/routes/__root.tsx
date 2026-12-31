import { createRootRouteWithContext, Outlet, useLocation } from '@tanstack/react-router';
import type { ComponentType } from 'react';
import { WorkspaceProvider } from '../core/workspace-context';

/** Anonymous portal visitors must never start session discovery or workspace subscriptions. */
export const rootRoute = createRootRouteWithContext<{
  ConsoleLayout: ComponentType;
  registerUnauthorizedHandler: (fn: () => void) => void;
}>()({
  component: function RootLayout() {
    const { registerUnauthorizedHandler, ConsoleLayout } = rootRoute.useRouteContext();
    const publicPortal = useLocation({
      select: (location) => location.pathname.startsWith('/public/'),
    });
    if (publicPortal) return <Outlet />;
    return (
      <WorkspaceProvider registerUnauthorizedHandler={registerUnauthorizedHandler}>
        <ConsoleLayout />
      </WorkspaceProvider>
    );
  },
});
