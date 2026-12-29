import { QueryClient } from '@tanstack/react-query';

/** Creates the workbench QueryClient with conservative retry defaults. */
export function createWorkbenchQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        retry: 1,
        refetchOnWindowFocus: false,
      },
    },
  });
}

/**
 * Evicts all cached server state belonging to a workspace (or the entire cache
 * when workspaceId is omitted) to prevent cross-workspace bleed on switch,
 * logout, or permission revocation.
 */
export function clearWorkspaceCache(queryClient: QueryClient, workspaceId?: string): void {
  if (!workspaceId) {
    queryClient.clear();
    return;
  }
  queryClient.removeQueries({ queryKey: [workspaceId] });
}
