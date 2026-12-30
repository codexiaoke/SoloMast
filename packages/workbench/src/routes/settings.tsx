import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { AgentCredentialsPage, SettingsHubPage } from '../features/settings';
import { rootRoute } from './__root';

const settingsSearchSchema = z.object({
  tab: z
    .enum(['connections', 'secrets', 'agent-credentials', 'configs'])
    .optional()
    .default('secrets'),
  projectId: z.string().optional().catch(undefined),
});

/** Keeps external credentials independent of the secret vault queries. */
export const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/settings',
  validateSearch: (search) => settingsSearchSchema.parse(search),
  component: function SettingsRoutePage() {
    const { tab, projectId } = settingsRoute.useSearch();
    if (tab === 'agent-credentials') return <AgentCredentialsPage projectId={projectId} />;
    return <SettingsHubPage initialTab={tab} />;
  },
});
