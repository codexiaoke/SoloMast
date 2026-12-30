/** Query key factory for workspace feedback inbox and public anonymous feedback tracking. */
export const feedbackKeys = {
  all: (workspaceId: string) => [workspaceId, 'feedback'] as const,
  list: (workspaceId: string) => [workspaceId, 'feedback', 'list'] as const,
  publicSlug: (slug: string) => ['public', 'feedback', slug] as const,
};
