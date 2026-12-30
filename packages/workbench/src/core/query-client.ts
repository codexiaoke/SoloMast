import { isUnauthorizedError, shouldRetryApiError } from '@solomast/api-client';
import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query';

export interface WorkbenchQueryClientOptions {
  /** Invoked once when an authenticated API query or mutation receives HTTP 401. */
  onUnauthorized?: () => void;
}

/**
 * Creates the workbench QueryClient with production retry rules (4xx never retried)
 * and centralized QueryCache/MutationCache 401 session-expiry handling.
 */
export function createWorkbenchQueryClient(options?: WorkbenchQueryClientOptions): QueryClient {
  const notifyUnauthorized = (error: unknown, skipRedirect?: boolean) => {
    if (skipRedirect) return;
    if (isUnauthorizedError(error)) {
      options?.onUnauthorized?.();
    }
  };

  return new QueryClient({
    queryCache: new QueryCache({
      onError: (error, query) => {
        const skip = Boolean(query.meta?.skipAuthRedirect);
        notifyUnauthorized(error, skip);
      },
    }),
    mutationCache: new MutationCache({
      onError: (error, _variables, _context, mutation) => {
        const skip = Boolean(mutation.meta?.skipAuthRedirect);
        notifyUnauthorized(error, skip);
      },
    }),
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        retry: shouldRetryApiError,
        refetchOnWindowFocus: false,
      },
      mutations: {
        retry: false,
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
