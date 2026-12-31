/** Workspace-scoped TanStack Query keys for the application error tracking center. */
export const errorKeys = {
  all: (workspaceId: string) => [workspaceId, 'errors'] as const,
  sources: (workspaceId: string) => [workspaceId, 'errors', 'sources'] as const,
  issues: (
    workspaceId: string,
    filter: {
      projectId?: string;
      status?: string;
      level?: string;
      platform?: string;
      environment?: string;
      includeTest?: boolean;
      q?: string;
      limit?: number;
      offset?: number;
    },
  ) => [workspaceId, 'errors', 'issues', filter] as const,
  detail: (workspaceId: string, issueId: string) =>
    [workspaceId, 'errors', 'detail', issueId] as const,
};
