import './styles.css';

import type { DesktopBridge } from '@solomast/desktop-bridge';
import { QueryClientProvider } from '@tanstack/react-query';
import { createHashHistory, createRouter, RouterProvider } from '@tanstack/react-router';
import { useMemo } from 'react';

import { ApiClientProvider, makeWorkbenchApiClient } from '../core/api-context';
import { DesktopBridgeProvider } from '../core/desktop-context';
import { createWorkbenchQueryClient } from '../core/query-client';
import { rootRoute } from '../routes/__root';
import { indexRoute } from '../routes/index';

const routeTree = rootRoute.addChildren([indexRoute]);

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
  const queryClient = useMemo(() => createWorkbenchQueryClient(), []);
  const apiClient = useMemo(() => makeWorkbenchApiClient(apiBaseUrl), [apiBaseUrl]);
  const router = useMemo(
    () =>
      createRouter({
        routeTree,
        history: useHashRouting ? createHashHistory() : undefined,
      }),
    [useHashRouting],
  );

  return (
    <DesktopBridgeProvider value={desktopBridge}>
      <ApiClientProvider value={apiClient}>
        <QueryClientProvider client={queryClient}>
          <RouterProvider router={router} />
        </QueryClientProvider>
      </ApiClientProvider>
    </DesktopBridgeProvider>
  );
}
