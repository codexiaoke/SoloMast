/** Query key factory for workspace-scoped project details. */
export const projectKeys = {
  all: (workspaceId: string) => [workspaceId, 'projects'] as const,
  detail: (workspaceId: string, projectId: string) => [workspaceId, 'projects', projectId] as const,
};
