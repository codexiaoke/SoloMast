/** Query key factory for workspace secrets, service connections, and layered configs. */
export const settingsKeys = {
  all: (workspaceId: string) => [workspaceId, 'settings'] as const,
  hub: (workspaceId: string) => [workspaceId, 'settings', 'hub'] as const,
  secrets: (workspaceId: string) => [workspaceId, 'settings', 'secrets'] as const,
};
