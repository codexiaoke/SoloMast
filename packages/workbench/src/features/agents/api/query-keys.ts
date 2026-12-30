/** Query key factory for workspace-scoped Agent Work Center and Model Management. */
export const agentsKeys = {
  all: (workspaceId: string) => [workspaceId, 'agents'] as const,
  center: (workspaceId: string) => [workspaceId, 'agents', 'center'] as const,
};
