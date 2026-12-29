import { createRootRoute, Outlet } from '@tanstack/react-router';

/** Top-level route shell for the shared SoloMast workbench router. */
export const rootRoute = createRootRoute({
  component: function RootLayout() {
    return (
      <div className="min-h-screen bg-[var(--surface-canvas)] text-[var(--ink-primary)]">
        <Outlet />
      </div>
    );
  },
});
