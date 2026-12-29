import type { HealthResponse } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import { overviewKeys } from './query-keys';

/** Queries the panel /api/v1/health endpoint through the generated OpenAPI client. */
export function usePanelHealth(scopeId = 'system') {
  const api = useApiClient();
  return useQuery<HealthResponse>({
    queryKey: overviewKeys.health(scopeId),
    queryFn: async () => {
      const { data, error } = await api.GET('/api/v1/health');
      if (error || !data) {
        throw new Error(error?.message ?? 'Unable to reach SoloMast panel.');
      }
      return data;
    },
  });
}
