/** Query key factory for workspace-scoped projects, details, and project memories. */
export const projectKeys = {
  all: (workspaceId: string) => [workspaceId, 'projects'] as const,
  list: (workspaceId: string) => [workspaceId, 'projects', 'list'] as const,
  detail: (workspaceId: string, projectId: string) =>
    [workspaceId, 'projects', 'detail', projectId] as const,
  memories: (workspaceId: string, projectId: string) =>
    [workspaceId, 'projects', 'detail', projectId, 'memories'] as const,
  sources: (workspaceId: string, projectId: string) =>
    [workspaceId, 'projects', 'detail', projectId, 'sources'] as const,
};
