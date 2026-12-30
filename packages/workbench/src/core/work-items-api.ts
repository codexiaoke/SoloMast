import {
  type CreateWorkItemRequest,
  createWorkItem,
  deleteWorkItem,
  listWorkItems,
  type SoloMastApiClient,
  type UpdateWorkItemRequest,
  updateWorkItem,
  type WorkItem,
  type WorkItemScope,
} from '@solomast/api-client';
import { queryOptions, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from './api-context';

/** Workspace-scoped TanStack Query keys shared cleanly by My Work, Overview, and Project Tasks. */
export const workItemsKeys = {
  all: (workspaceId: string) => [workspaceId, 'work-items'] as const,
  list: (workspaceId: string, scope: WorkItemScope | 'project', projectId?: string) =>
    [workspaceId, 'work-items', scope, projectId ?? 'all'] as const,
};

/** TanStack Query v5 options factory loading workspace-scoped work items. */
export function workItemsQueryOptions(
  client: SoloMastApiClient,
  workspaceId: string,
  options: { scope?: WorkItemScope; projectId?: string } = {},
) {
  const scopeKey = options.projectId ? 'project' : (options.scope ?? 'all');
  return queryOptions<WorkItem[]>({
    queryKey: workItemsKeys.list(workspaceId, scopeKey, options.projectId),
    // External agents write independently of this client, including while a tab is suspended.
    staleTime: 0,
    refetchOnWindowFocus: true,
    enabled: Boolean(workspaceId) && (scopeKey !== 'project' || Boolean(options.projectId)),
    queryFn: async ({ signal }) => {
      // Project counts, filters and board columns must include items beyond the first API page.
      const items: WorkItem[] = [];
      for (;;) {
        const page = await listWorkItems({
          client,
          path: { workspaceId },
          query: {
            scope: options.projectId ? undefined : options.scope,
            projectId: options.projectId,
            limit: 100,
            offset: items.length,
          },
          signal,
        });
        items.push(...page.items);
        if (!options.projectId || !page.items.length || items.length >= page.total) return items;
      }
    },
  });
}

/** Queries workspace or project work items via GET /api/v1/workspaces/{workspaceId}/work-items. */
export function useWorkItems(
  workspaceId: string,
  options: { scope?: WorkItemScope; projectId?: string } = {},
) {
  const client = useApiClient();
  return useQuery(workItemsQueryOptions(client, workspaceId, options));
}

/** Creates a project task, personal task, or quick inbox capture. */
export function useCreateWorkItem(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateWorkItemRequest) =>
      createWorkItem({
        client,
        path: { workspaceId },
        body,
      }),
    onSuccess: () => {
      // Cross-module invalidation keeps My Work, Project Detail Tasks, Overview, and Timeline synced.
      void queryClient.invalidateQueries({ queryKey: workItemsKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'overview'] });
    },
  });
}

/** Updates work item status, priority, schedule, or project binding. */
export function useUpdateWorkItem(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ workItemId, body }: { workItemId: string; body: UpdateWorkItemRequest }) =>
      updateWorkItem({
        client,
        path: { workspaceId, workItemId },
        body,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: workItemsKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'overview'] });
    },
  });
}

/** Deletes a work item from the workspace. */
export function useDeleteWorkItem(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (workItemId: string) =>
      deleteWorkItem({
        client,
        path: { workspaceId, workItemId },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: workItemsKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'overview'] });
    },
  });
}
