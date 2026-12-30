import { listSecrets, type SecretSummary, type SoloMastApiClient } from '@solomast/api-client';
import { queryOptions } from '@tanstack/react-query';

import { settingsKeys } from './query-keys';

/** TanStack Query v5 options factory for workspace-scoped encrypted secret summaries. */
export function secretsListQueryOptions(client: SoloMastApiClient, workspaceId: string) {
  return queryOptions<SecretSummary[]>({
    queryKey: settingsKeys.secrets(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listSecrets({
        client,
        path: { workspaceId },
        signal,
      });
      return res.items;
    },
  });
}
