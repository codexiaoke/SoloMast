import { createRootRoute } from '@tanstack/react-router';

import { ConsoleLayout } from '../app/console-layout';

/** Top-level route shell delegating layout orchestration to ConsoleLayout. */
export const rootRoute = createRootRoute({
  component: ConsoleLayout,
});
