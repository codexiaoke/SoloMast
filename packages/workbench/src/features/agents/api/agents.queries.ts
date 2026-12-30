import {
  type AiModel,
  type AiUsageSummaryResponse,
  getAiUsageSummary,
  getHarnessSession,
  type HarnessSession,
  type HarnessSessionDetailResponse,
  listAiModels,
  listHarnessSessions,
  listSecrets,
  type SecretSummary,
  type SoloMastApiClient,
} from '@solomast/api-client';
import { queryOptions } from '@tanstack/react-query';

import { agentsKeys } from './query-keys';

/** TanStack Query v5 options factory for workspace AI model profiles. */
export function aiModelsQueryOptions(client: SoloMastApiClient, workspaceId: string) {
  return queryOptions<AiModel[]>({
    queryKey: agentsKeys.models(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listAiModels({ client, path: { workspaceId }, signal });
      return res.items;
    },
  });
}

/** TanStack Query v5 options factory for aggregated AI token usage and estimated costs. */
export function aiUsageQueryOptions(client: SoloMastApiClient, workspaceId: string) {
  return queryOptions<AiUsageSummaryResponse>({
    queryKey: agentsKeys.usage(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }) => getAiUsageSummary({ client, path: { workspaceId }, signal }),
  });
}

/** TanStack Query v5 options factory for secrets selectable inside AI model forms. */
export function agentSecretsQueryOptions(client: SoloMastApiClient, workspaceId: string) {
  return queryOptions<SecretSummary[]>({
    queryKey: agentsKeys.secrets(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listSecrets({ client, path: { workspaceId }, signal });
      return res.items;
    },
  });
}

/** TanStack Query v5 options factory for the caller's private cloud Harness sessions. */
export function harnessSessionsQueryOptions(client: SoloMastApiClient, workspaceId: string) {
  return queryOptions<HarnessSession[]>({
    queryKey: agentsKeys.sessions(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listHarnessSessions({ client, path: { workspaceId }, signal });
      return res.items;
    },
  });
}

/** TanStack Query v5 options factory for one private cloud Harness session and its messages. */
export function harnessSessionDetailQueryOptions(
  client: SoloMastApiClient,
  workspaceId: string,
  sessionId: string,
) {
  return queryOptions<HarnessSessionDetailResponse>({
    queryKey: agentsKeys.sessionDetail(workspaceId, sessionId),
    enabled: Boolean(workspaceId) && Boolean(sessionId),
    queryFn: ({ signal }) =>
      getHarnessSession({
        client,
        path: { workspaceId, sessionId },
        signal,
      }),
  });
}
