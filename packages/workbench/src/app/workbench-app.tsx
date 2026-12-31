import './styles.css';

import type { DesktopBridge } from '@solomast/desktop-bridge';
import { QueryClientProvider } from '@tanstack/react-query';
import { createHashHistory, createRouter, RouterProvider } from '@tanstack/react-router';
import { useCallback, useMemo, useRef } from 'react';

import { ApiClientProvider, makeWorkbenchApiClient } from '../core/api-context';
import { DesktopBridgeProvider } from '../core/desktop-context';
import { createWorkbenchQueryClient } from '../core/query-client';

import { OverviewHomePage } from '../features/overview';
import { rootRoute } from '../routes/__root';
import { agentsRoute } from '../routes/agents';
import { analyticsRoute } from '../routes/analytics';
import { devicesRoute } from '../routes/devices';
import { errorsRoute } from '../routes/errors';
import { feedbackRoute } from '../routes/feedback';
import { ideasRoute } from '../routes/ideas';
import { indexRoute } from '../routes/index';
import { infrastructureRoute } from '../routes/infrastructure';
import { inviteRoute } from '../routes/invite';
import { loginRoute } from '../routes/login';
import { myWorkRoute } from '../routes/my-work';
import { observabilityRoute } from '../routes/observability';
import { operationsRoute } from '../routes/operations';
import { projectDetailRoute } from '../routes/project-detail';
import { projectsRoute } from '../routes/projects';
import { projectsImportRoute } from '../routes/projects-import';
import { publicDownloadsRoute } from '../routes/public-downloads';
import { publicFeedbackRoute } from '../routes/public-feedback';
import { publicRepoRoute } from '../routes/public-repo';
import { releasesRoute } from '../routes/releases';
import { repoDetailRoute } from '../routes/repo-detail';
import { reposRoute } from '../routes/repos';
import { reposImportsRoute } from '../routes/repos-imports';
import { reposPullsRoute } from '../routes/repos-pulls';
import { settingsRoute } from '../routes/settings';
import { timelineRoute } from '../routes/timeline';
import { ConsoleLayout } from './console-layout';

const routeTree = rootRoute.addChildren([
  indexRoute,
  myWorkRoute,
  ideasRoute,
  agentsRoute,
  devicesRoute,
  infrastructureRoute,
  observabilityRoute,
  errorsRoute,
  analyticsRoute,
  releasesRoute,
  publicDownloadsRoute,
  feedbackRoute,
  publicFeedbackRoute,
  settingsRoute,
  projectsRoute,
  projectsImportRoute,
  reposRoute,
  repoDetailRoute,
  publicRepoRoute,
  reposPullsRoute,
  reposImportsRoute,
  projectDetailRoute,
  operationsRoute,
  timelineRoute,
  inviteRoute,
  loginRoute,
]);

export interface WorkbenchAppProps {
  /** Base URL of the SoloMast Go panel API (empty string uses same origin). */
  apiBaseUrl: string;
  /** Restricted desktop bridge inside Electron, or null in standard Web browsers. */
  desktopBridge: DesktopBridge | null;
  /** Uses hash routing inside Electron file:// bundles where History API paths fail. */
  useHashRouting?: boolean;
}

/** Root React component mounted identically by @solomast/web and @solomast/desktop. */
export function WorkbenchApp({
  apiBaseUrl,
  desktopBridge,
  useHashRouting = false,
}: WorkbenchAppProps) {
  const unauthorizedRef = useRef<() => void>(() => {});
  const registerUnauthorizedHandler = useCallback((fn: () => void) => {
    unauthorizedRef.current = fn;
  }, []);

  const queryClient = useMemo(
    () =>
      createWorkbenchQueryClient({
        onUnauthorized: () => unauthorizedRef.current(),
      }),
    [],
  );
  const apiClient = useMemo(() => makeWorkbenchApiClient(apiBaseUrl), [apiBaseUrl]);
  const router = useMemo(
    () =>
      createRouter({
        routeTree,
        context: { registerUnauthorizedHandler, ConsoleLayout },
        history: useHashRouting ? createHashHistory() : undefined,
        defaultNotFoundComponent: OverviewHomePage,
      }),
    [useHashRouting, registerUnauthorizedHandler],
  );

  return (
    <DesktopBridgeProvider value={desktopBridge}>
      <ApiClientProvider client={apiClient} baseUrl={apiBaseUrl}>
        <QueryClientProvider client={queryClient}>
          <RouterProvider router={router} />
        </QueryClientProvider>
      </ApiClientProvider>
    </DesktopBridgeProvider>
  );
}
