import { getHealth, type HealthResponse } from '@solomast/api-client';
import { queryOptions, useQuery } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import { overviewKeys } from './query-keys';

/** TanStack Query v5 options factory for panel health checks. */
export function panelHealthQueryOptions(
  client: ReturnType<typeof useApiClient>,
  scopeId = 'system',
) {
  return queryOptions<HealthResponse>({
    queryKey: overviewKeys.health(scopeId),
    queryFn: ({ signal }) => getHealth({ client, signal }),
  });
}

/** Queries the panel /api/v1/health endpoint through the generated Hey API SDK. */
export function usePanelHealth(scopeId = 'system') {
  const client = useApiClient();
  return useQuery(panelHealthQueryOptions(client, scopeId));
}
