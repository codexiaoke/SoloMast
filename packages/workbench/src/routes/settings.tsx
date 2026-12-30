import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { SettingsHubPage } from '../features/settings';
import { rootRoute } from './__root';

const settingsSearchSchema = z.object({
  tab: z.enum(['connections', 'secrets', 'configs']).optional().default('connections'),
});

/** Thin route for service connections, encrypted secret refs, and layered configuration. */
export const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/settings',
  validateSearch: (search) => settingsSearchSchema.parse(search),
  component: function SettingsRoutePage() {
    const { tab } = settingsRoute.useSearch();
    return <SettingsHubPage initialTab={tab} />;
  },
});
