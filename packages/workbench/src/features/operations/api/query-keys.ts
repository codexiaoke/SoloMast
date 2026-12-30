/** Query key factory for workspace-scoped approval queues and background tasks. */
export const operationsKeys = {
  all: (workspaceId: string) => [workspaceId, 'operations'] as const,
  center: (workspaceId: string) => [workspaceId, 'operations', 'center'] as const,
};
