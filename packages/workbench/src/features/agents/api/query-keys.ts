/** Query key factory for workspace-scoped AI Models, Usage, and Cloud Harness. */
export const agentsKeys = {
  all: (workspaceId: string) => [workspaceId, 'agents'] as const,
  models: (workspaceId: string) => [workspaceId, 'agents', 'models'] as const,
  usage: (workspaceId: string) => [workspaceId, 'agents', 'usage'] as const,
  secrets: (workspaceId: string) => [workspaceId, 'agents', 'secrets'] as const,
  sessions: (workspaceId: string) => [workspaceId, 'agents', 'sessions'] as const,
  sessionDetail: (workspaceId: string, sessionId: string) =>
    [workspaceId, 'agents', 'sessions', sessionId] as const,
};
