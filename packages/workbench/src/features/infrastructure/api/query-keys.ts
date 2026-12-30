/** Query key factory for workspace-scoped infrastructure, frp tunnels, and topology data. */
export const infrastructureKeys = {
  all: (workspaceId: string) => [workspaceId, 'infrastructure'] as const,
  hub: (workspaceId: string) => [workspaceId, 'infrastructure', 'hub'] as const,
};
