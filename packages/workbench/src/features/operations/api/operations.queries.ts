import {
  type BackgroundTask,
  listBackgroundTasks,
  type SoloMastApiClient,
} from '@solomast/api-client';
import { queryOptions } from '@tanstack/react-query';

import { operationsKeys } from './query-keys';

/** TanStack Query v5 options factory for persisted River-backed background tasks. */
export function backgroundTasksQueryOptions(client: SoloMastApiClient, workspaceId: string) {
  return queryOptions<BackgroundTask[]>({
    queryKey: [...operationsKeys.center(workspaceId), 'tasks'] as const,
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listBackgroundTasks({
        client,
        path: { workspaceId },
        query: { limit: 100 },
        signal,
      });
      return res.items;
    },
  });
}
