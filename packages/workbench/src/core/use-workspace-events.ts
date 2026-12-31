import { subscribeWorkspaceEvents } from '@solomast/api-client';
import { useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';

import { useApiBaseUrl } from './api-context';
import { publishHarnessDelta } from './harness-stream';
import { workItemsKeys } from './work-items-api';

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

    // A report may also append a handoff to project memory and the timeline.
    const refreshReports = () => {
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'external-agents'] });
      void queryClient.invalidateQueries({
        queryKey: [workspaceId, 'projects', 'detail'],
        predicate: (q) => q.queryKey[4] === 'memories',
      });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
    };
    const close = subscribeWorkspaceEvents({
      baseUrl,
      workspaceId,
      onOpen: (isReconnect) => {
        // Reconcile server state after transient SSE disconnects so missed events never leave stale badges.
        if (isReconnect) {
          refreshReports();
          void queryClient.invalidateQueries({
            queryKey: [workspaceId, 'projects', 'environments'],
          });
          void queryClient.invalidateQueries({ queryKey: [workspaceId, 'projects', 'iterations'] });
          void queryClient.invalidateQueries({ queryKey: [workspaceId, 'projects', 'documents'] });
          void queryClient.invalidateQueries({ queryKey: workItemsKeys.all(workspaceId) });
          void queryClient.invalidateQueries({ queryKey: [workspaceId, 'operations'] });
          void queryClient.invalidateQueries({ queryKey: [workspaceId, 'ideas'] });
          void queryClient.invalidateQueries({ queryKey: [workspaceId, 'shell'] });
          void queryClient.invalidateQueries({ queryKey: [workspaceId, 'notifications'] });
        }
      },
      onEvent: (event) => {
        switch (event.type) {
          case 'agent.reported':
            refreshReports();
            return;
          case 'environment.changed':
            // A service update changes both the overview links and the deployment history.
            void queryClient.invalidateQueries({
              queryKey: [workspaceId, 'projects', 'environments'],
            });
            void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
            return;
          case 'iteration.changed':
            // Agent edits affect the sidebar ring, overview and history together.
            void queryClient.invalidateQueries({
              queryKey: [workspaceId, 'projects', 'iterations'],
            });
            void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
            return;
          case 'document.changed':
            // Revisions and review outcomes arrive from agents outside this client.
            void queryClient.invalidateQueries({
              queryKey: [workspaceId, 'projects', 'documents'],
            });
            void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
            return;
          case 'work_item.changed':
            // Agent writes affect both the project tree and the owner's daily schedule.
            void queryClient.invalidateQueries({ queryKey: workItemsKeys.all(workspaceId) });
            void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
            return;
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
          case 'notification.created':
            void queryClient.invalidateQueries({ queryKey: [workspaceId, 'notifications'] });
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
