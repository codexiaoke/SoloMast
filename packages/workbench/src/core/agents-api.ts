import {
  type CreateExternalAgentRequest,
  createExternalAgent,
  deleteAgentProjectGrant,
  deleteExternalAgent,
  getProjectAgentActivity,
  listExternalAgents,
  restoreExternalAgent,
  revokeExternalAgent,
  rotateExternalAgentToken,
  type UpsertAgentProjectGrantRequest,
  upsertAgentProjectGrant,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from './api-context';

/** Workspace-scoped TanStack Query keys for project collaboration. */
export const externalAgentsKeys = {
  all: (workspaceId: string) => [workspaceId, 'external-agents'] as const,
};

/** Lists credential metadata and grants without caching issued plaintext tokens. */
export function useAgentCredentialList(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [...externalAgentsKeys.all(workspaceId), 'credentials'],
    queryFn: async ({ signal }) =>
      (await listExternalAgents({ client, path: { workspaceId }, signal })).items,
  });
}

/** Shares only project-scoped latest reports across project views. */
export function useProjectAgentActivity(workspaceId: string, projectId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [...externalAgentsKeys.all(workspaceId), 'activity', projectId],
    enabled: Boolean(workspaceId && projectId),
    staleTime: 0,
    refetchOnWindowFocus: true,
    queryFn: ({ signal }) =>
      getProjectAgentActivity({ client, path: { workspaceId, projectId }, signal }),
  });
}

/** Registers a new external agent credential and returns its one-time plaintext token. */
export function useCreateExternalAgent(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    gcTime: 0,
    mutationFn: (body: CreateExternalAgentRequest) =>
      createExternalAgent({
        client,
        path: { workspaceId },
        body,
      }),
    onSuccess: () => {
      // Sync project activity and timeline after credential issuance.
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
    gcTime: 0,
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
