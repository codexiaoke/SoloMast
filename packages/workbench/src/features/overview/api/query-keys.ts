/** Query key factory scoped by workspaceId (or 'system' for global health checks). */
export const overviewKeys = {
  all: (scopeId: string) => [scopeId, 'overview'] as const,
  health: (scopeId: string) => [scopeId, 'overview', 'health'] as const,
  dashboard: (scopeId: string) => [scopeId, 'overview', 'dashboard'] as const,
};
