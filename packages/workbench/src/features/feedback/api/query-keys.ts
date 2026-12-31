/** Query key factory for workspace feedback inbox, portals, and public anonymous tracking. */
export const feedbackKeys = {
  all: (workspaceId: string) => [workspaceId, 'feedback'] as const,
  portals: (workspaceId: string) => [workspaceId, 'feedback', 'portals'] as const,
  items: (workspaceId: string, filter: Record<string, unknown>) =>
    [workspaceId, 'feedback', 'items', filter] as const,
  publicPortal: (slug: string) => ['public', 'feedback', slug, 'portal'] as const,
  publicTrack: (slug: string, token: string) =>
    ['public', 'feedback', slug, 'track', token] as const,
};
