import {
  type CreateAiModelRequest,
  type CreateHarnessSessionRequest,
  compactHarnessSession,
  createAiModel,
  createHarnessSession,
  deleteAiModel,
  probeAiModel,
  type SendHarnessMessageRequest,
  sendHarnessMessage,
  switchHarnessSessionModel,
  type UpdateAiModelRequest,
  updateAiModel,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import {
  type AgentHubRecord,
  readPlatformV1Dataset,
  updatePlatformV1Dataset,
} from '../../../core/platform-store';
import {
  agentSecretsQueryOptions,
  aiModelsQueryOptions,
  aiUsageQueryOptions,
  harnessSessionDetailQueryOptions,
  harnessSessionsQueryOptions,
} from './agents.queries';
import { agentsKeys } from './query-keys';

/** Preview query for M3 external MCP/CLI Agents until B12/B13 backend endpoints land. */
export function useExternalAgentsPreview(workspaceId: string) {
  return useQuery<AgentHubRecord[]>({
    queryKey: agentsKeys.center(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async () => readPlatformV1Dataset().agentHub,
  });
}

/** Toggles preview external Agent state (M3 placeholder). */
export function useToggleAgentHubState(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ agentId, revoke }: { agentId: string; revoke: boolean }) => {
      updatePlatformV1Dataset((draft) => {
        const agent = draft.agentHub.find((a) => a.id === agentId);
        if (!agent) return;
        agent.state = revoke ? 'revoked' : 'active';
        agent.expiry = revoke ? '已紧急吊销 · 凭证立即失效' : '临时授权 · 已恢复 30 分钟';
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: agentsKeys.center(workspaceId) });
    },
  });
}

/** Queries real AI model profiles visible to the caller in workspaceId. */
export function useAIModels(workspaceId: string) {
  const client = useApiClient();
  return useQuery(aiModelsQueryOptions(client, workspaceId));
}

/** Queries real workspace AI token consumption and estimated USD spend. */
export function useAIUsageSummary(workspaceId: string) {
  const client = useApiClient();
  return useQuery(aiUsageQueryOptions(client, workspaceId));
}

/** Queries real vault secret summaries selectable when creating an AI model. */
export function useAgentSecretOptions(workspaceId: string) {
  const client = useApiClient();
  return useQuery(agentSecretsQueryOptions(client, workspaceId));
}

/** Creates a new AI model profile bound only to an encrypted secretId reference. */
export function useCreateAIModel(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateAiModelRequest) =>
      createAiModel({ client, path: { workspaceId }, body }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: agentsKeys.models(workspaceId) });
    },
  });
}

/** Updates mutable fields (such as enabled flag or monthly budget) on an AI model profile. */
export function useUpdateAIModel(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ modelId, body }: { modelId: string; body: UpdateAiModelRequest }) =>
      updateAiModel({ client, path: { workspaceId, modelId }, body }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: agentsKeys.models(workspaceId) });
    },
  });
}

/** Deletes an AI model profile from the workspace. */
export function useDeleteAIModel(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (modelId: string) => deleteAiModel({ client, path: { workspaceId, modelId } }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: agentsKeys.models(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: agentsKeys.usage(workspaceId) });
    },
  });
}

/** Probes upstream connectivity and measured latency for a configured AI model profile. */
export function useProbeAIModel(workspaceId: string) {
  const client = useApiClient();
  return useMutation({
    mutationFn: (modelId: string) => probeAiModel({ client, path: { workspaceId, modelId } }),
  });
}

/** Queries the caller's private cloud Agent Harness sessions in workspaceId. */
export function useHarnessSessions(workspaceId: string) {
  const client = useApiClient();
  return useQuery(harnessSessionsQueryOptions(client, workspaceId));
}

/** Queries one private cloud Agent Harness session along with its message log. */
export function useHarnessSessionDetail(workspaceId: string, sessionId: string) {
  const client = useApiClient();
  return useQuery(harnessSessionDetailQueryOptions(client, workspaceId, sessionId));
}

/** Creates a private cloud Agent Harness session bound to a manually selected model. */
export function useCreateHarnessSession(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateHarnessSessionRequest) =>
      createHarnessSession({ client, path: { workspaceId }, body }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: agentsKeys.sessions(workspaceId) });
    },
  });
}

/** Executes one read-only analysis turn inside a private cloud Agent Harness session. */
export function useSendHarnessMessage(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ sessionId, body }: { sessionId: string; body: SendHarnessMessageRequest }) =>
      sendHarnessMessage({ client, path: { workspaceId, sessionId }, body }),
    onSuccess: (_data, vars) => {
      void queryClient.invalidateQueries({
        queryKey: agentsKeys.sessionDetail(workspaceId, vars.sessionId),
      });
      void queryClient.invalidateQueries({ queryKey: agentsKeys.sessions(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: agentsKeys.usage(workspaceId) });
    },
  });
}

/** Manually switches the active model on a Harness session while preserving full history. */
export function useSwitchHarnessModel(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ sessionId, modelId }: { sessionId: string; modelId: string }) =>
      switchHarnessSessionModel({
        client,
        path: { workspaceId, sessionId },
        body: { modelId },
      }),
    onSuccess: (_data, vars) => {
      void queryClient.invalidateQueries({
        queryKey: agentsKeys.sessionDetail(workspaceId, vars.sessionId),
      });
      void queryClient.invalidateQueries({ queryKey: agentsKeys.sessions(workspaceId) });
    },
  });
}

/** Manually compacts earlier unpinned messages into compacted_summary while keeping raw rows. */
export function useCompactHarnessSession(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({
      sessionId,
      keepRecentMessages = 4,
    }: {
      sessionId: string;
      keepRecentMessages?: number;
    }) =>
      compactHarnessSession({
        client,
        path: { workspaceId, sessionId },
        body: { keepRecentMessages },
      }),
    onSuccess: (_data, vars) => {
      void queryClient.invalidateQueries({
        queryKey: agentsKeys.sessionDetail(workspaceId, vars.sessionId),
      });
      void queryClient.invalidateQueries({ queryKey: agentsKeys.sessions(workspaceId) });
    },
  });
}
