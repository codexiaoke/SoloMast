import { subscribeWorkspaceEvents } from '@solomast/api-client';
import { useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';

import { useApiBaseUrl } from './api-context';
import { publishHarnessDelta } from './harness-stream';

/**
 * Maintains a single authenticated SSE connection per active workspace, routing
 * high-frequency harness.delta chunks to memory subscribers and task lifecycle
 * updates to targeted TanStack Query invalidations (including reconnect catch-up).
 */
export function useWorkspaceEvents(workspaceId: string, enabled: boolean): void {
  const queryClient = useQueryClient();
  const baseUrl = useApiBaseUrl();

  useEffect(() => {
    if (!enabled || !workspaceId) return;

    const close = subscribeWorkspaceEvents({
      baseUrl,
      workspaceId,
      onOpen: (isReconnect) => {
        // Reconcile server state after transient SSE disconnects so missed events never leave stale badges.
        if (isReconnect) {
          void queryClient.invalidateQueries({ queryKey: [workspaceId, 'operations'] });
          void queryClient.invalidateQueries({ queryKey: [workspaceId, 'ideas'] });
          void queryClient.invalidateQueries({ queryKey: [workspaceId, 'shell'] });
        }
      },
      onEvent: (event) => {
        switch (event.type) {
          case 'harness.delta':
            publishHarnessDelta(event.payload);
            return;
          case 'task.progress':
            void queryClient.invalidateQueries({ queryKey: [workspaceId, 'operations'] });
            return;
          case 'task.completed':
          case 'task.failed':
          case 'task.canceled':
            void queryClient.invalidateQueries({ queryKey: [workspaceId, 'operations'] });
            void queryClient.invalidateQueries({ queryKey: [workspaceId, 'ideas'] });
            void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
            void queryClient.invalidateQueries({ queryKey: [workspaceId, 'agents'] });
            void queryClient.invalidateQueries({ queryKey: [workspaceId, 'shell'] });
            return;
          case 'ready':
            return;
        }
      },
    });

    return () => {
      close();
    };
  }, [baseUrl, enabled, queryClient, workspaceId]);
}
