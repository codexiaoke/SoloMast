import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { NotificationSettingsPage } from '../features/notifications';
import {
  AgentCredentialsPage,
  ConfigurationPage,
  DesktopClientSettingsPage,
  SettingsHubPage,
} from '../features/settings';
import { rootRoute } from './__root';

const settingsSearchSchema = z.object({
  tab: z
    .enum(['connections', 'secrets', 'agent-credentials', 'configs', 'notifications', 'desktop'])
    .optional()
    .default('secrets'),
  configScope: z.string().optional().catch(undefined),
  projectId: z.string().optional().catch(undefined),
});

/** Keeps external credentials independent of the secret vault queries. */
export const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/settings',
  validateSearch: (search) => settingsSearchSchema.parse(search),
  component: function SettingsRoutePage() {
    const { tab, projectId, configScope } = settingsRoute.useSearch();
    if (tab === 'agent-credentials') return <AgentCredentialsPage projectId={projectId} />;
    if (tab === 'configs')
      return <ConfigurationPage projectId={projectId ?? ''} selected={configScope ?? 'project'} />;
    if (tab === 'notifications') return <NotificationSettingsPage />;
    if (tab === 'desktop') return <DesktopClientSettingsPage />;
    return <SettingsHubPage initialTab={tab} />;
  },
});
