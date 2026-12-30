/** Query key factory for workspace-scoped Idea Pool, research reports, and model choices. */
export const ideasKeys = {
  all: (workspaceId: string) => [workspaceId, 'ideas'] as const,
  list: (workspaceId: string) => [workspaceId, 'ideas', 'list'] as const,
  categories: (workspaceId: string) => [workspaceId, 'ideas', 'categories'] as const,
  reports: (workspaceId: string, ideaId: string) =>
    [workspaceId, 'ideas', ideaId, 'reports'] as const,
  models: (workspaceId: string) => [workspaceId, 'ideas', 'models'] as const,
};
