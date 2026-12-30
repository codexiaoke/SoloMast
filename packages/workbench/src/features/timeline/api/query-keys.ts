/** Query key factory for workspace-scoped operation timeline audit feeds. */
export const timelineKeys = {
  all: (workspaceId: string) => [workspaceId, 'timeline'] as const,
  feed: (workspaceId: string) => [workspaceId, 'timeline', 'feed'] as const,
};
