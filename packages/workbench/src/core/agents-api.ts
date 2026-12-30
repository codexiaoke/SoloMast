import {
  type CreateAgentReportRequest,
  type CreateExternalAgentRequest,
  createAgentReport,
  createExternalAgent,
  deleteAgentProjectGrant,
  deleteExternalAgent,
  type ExternalAgent,
  listExternalAgents,
  listProjects,
  type Project,
  restoreExternalAgent,
  revokeExternalAgent,
  rotateExternalAgentToken,
  type SoloMastApiClient,
  type UpsertAgentProjectGrantRequest,
  upsertAgentProjectGrant,
} from '@solomast/api-client';
import { queryOptions, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from './api-context';

/** Workspace-scoped TanStack Query keys shared by Agent Center, MCP Setup, and Project Detail. */
export const externalAgentsKeys = {
  all: (workspaceId: string) => [workspaceId, 'external-agents'] as const,
  projectOptions: (workspaceId: string) => [workspaceId, 'projects', 'options'] as const,
};

/** TanStack Query v5 options loading workspace external agents, grants, and latest reports. */
export function externalAgentsQueryOptions(client: SoloMastApiClient, workspaceId: string) {
  return queryOptions<ExternalAgent[]>({
    queryKey: externalAgentsKeys.all(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listExternalAgents({
        client,
        path: { workspaceId },
        signal,
      });
      return res.items;
    },
  });
}

/** Loads workspace projects for authorization pickers without cross-feature imports. */
export function useWorkspaceProjectOptions(workspaceId: string) {
  const client = useApiClient();
  return useQuery<Project[]>({
    queryKey: externalAgentsKeys.projectOptions(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listProjects({
        client,
        path: { workspaceId },
        query: { limit: 100 },
        signal,
      });
      return res.items;
    },
  });
}

/** Lists external agents, project grants, and latest progress reports for a workspace. */
export function useExternalAgents(workspaceId: string) {
  const client = useApiClient();
  return useQuery(externalAgentsQueryOptions(client, workspaceId));
}

/** Registers a new external agent credential and returns its one-time plaintext token. */
export function useCreateExternalAgent(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateExternalAgentRequest) =>
      createExternalAgent({
        client,
        path: { workspaceId },
        body,
      }),
    onSuccess: () => {
      // Sync Agent Center, Project Grants, and Operation Timeline after credential issuance.
      void queryClient.invalidateQueries({ queryKey: externalAgentsKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
    },
  });
}

/** Immediately revokes an external agent credential. */
export function useRevokeExternalAgent(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (agentId: string) =>
      revokeExternalAgent({
        client,
        path: { workspaceId, agentId },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: externalAgentsKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
    },
  });
}

/** Restores a previously revoked external agent credential. */
export function useRestoreExternalAgent(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (agentId: string) =>
      restoreExternalAgent({
        client,
        path: { workspaceId, agentId },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: externalAgentsKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
    },
  });
}

/** Rotates an external agent bearer token and returns the replacement token once. */
export function useRotateExternalAgentToken(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (agentId: string) =>
      rotateExternalAgentToken({
        client,
        path: { workspaceId, agentId },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: externalAgentsKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
    },
  });
}

/** Permanently deletes an external agent identity and all project grants. */
export function useDeleteExternalAgent(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (agentId: string) =>
      deleteExternalAgent({
        client,
        path: { workspaceId, agentId },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: externalAgentsKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
    },
  });
}

/** Pushes a manual progress or handover report under an external agent identity. */
export function useCreateAgentReport(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ agentId, body }: { agentId: string; body: CreateAgentReportRequest }) =>
      createAgentReport({
        client,
        path: { workspaceId, agentId },
        body,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: externalAgentsKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
    },
  });
}

/** Grants or updates an external agent's permission level on a specific project. */
export function useUpsertAgentProjectGrant(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({
      projectId,
      agentId,
      body,
    }: {
      projectId: string;
      agentId: string;
      body: UpsertAgentProjectGrantRequest;
    }) =>
      upsertAgentProjectGrant({
        client,
        path: { workspaceId, projectId, agentId },
        body,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: externalAgentsKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
    },
  });
}

/** Removes an external agent's authorization from a specific project. */
export function useDeleteAgentProjectGrant(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ projectId, agentId }: { projectId: string; agentId: string }) =>
      deleteAgentProjectGrant({
        client,
        path: { workspaceId, projectId, agentId },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: externalAgentsKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
    },
  });
}
