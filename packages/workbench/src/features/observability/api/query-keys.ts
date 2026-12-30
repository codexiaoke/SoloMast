/** Query key factory for workspace-scoped observability, logs, and backups. */
export const observabilityKeys = {
  all: (workspaceId: string) => [workspaceId, 'observability'] as const,
  hub: (workspaceId: string) => [workspaceId, 'observability', 'hub'] as const,
};
