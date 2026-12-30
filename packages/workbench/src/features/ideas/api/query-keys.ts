/** Query key factory for workspace-scoped idea pool records. */
export const ideasKeys = {
  all: (workspaceId: string) => [workspaceId, 'ideas'] as const,
  list: (workspaceId: string) => [workspaceId, 'ideas', 'list'] as const,
};
