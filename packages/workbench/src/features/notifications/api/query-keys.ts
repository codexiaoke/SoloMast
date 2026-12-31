/** Workspace-scoped TanStack Query keys for the unified message center and channels. */
export const notifyKeys = {
  all: (workspaceId: string) => [workspaceId, 'notifications'] as const,
  inbox: (
    workspaceId: string,
    filter: {
      workspaceFilter?: string;
      category?: string;
      unreadOnly?: boolean;
      limit?: number;
      offset?: number;
    },
  ) => [workspaceId, 'notifications', 'inbox', filter] as const,
  unreadBadge: (workspaceId: string) => [workspaceId, 'notifications', 'unread-badge'] as const,
  channels: (workspaceId: string) => [workspaceId, 'notifications', 'channels'] as const,
  deliveries: (
    workspaceId: string,
    filter: { channelId?: string; status?: string; limit?: number; offset?: number },
  ) => [workspaceId, 'notifications', 'deliveries', filter] as const,
};
