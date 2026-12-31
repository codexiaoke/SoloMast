import { cancelBackgroundTask } from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import { mapApiTaskToRecord } from '../../../core/task-adapter';
import type { BackgroundTaskRecord } from '../../../core/workbench-store';
import { backgroundTasksQueryOptions } from './operations.queries';
import { operationsKeys } from './query-keys';

/** Queries real River-backed background tasks from GET /api/v1/workspaces/{workspaceId}/tasks. */
export function useBackgroundTasks(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    ...backgroundTasksQueryOptions(client, workspaceId),
    select: (items): BackgroundTaskRecord[] => items.map(mapApiTaskToRecord),
  });
}

/** Requests cancellation on a queued or running River background task via POST /tasks/{id}/cancel. */
export function useCancelBackgroundTask(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (taskId: string) =>
      cancelBackgroundTask({
        client,
        path: { workspaceId, taskId },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: operationsKeys.all(workspaceId) });
      // Cross-module invalidation updates Idea Pool running badges and Shell counts.
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'ideas'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'shell'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'overview'] });
    },
  });
}
