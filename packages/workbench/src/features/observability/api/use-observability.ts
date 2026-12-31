import { type GetDeviceMetricsData, getDeviceMetrics } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useApiClient } from '../../../core/api-context';
import { useRefreshModeStore } from '../../../shared/hooks/use-refresh-mode';

export type MetricWindow = GetDeviceMetricsData['query']['window'];

const interval = { '15m': 5000, '1h': 15000, '6h': 30000, '24h': 60000, '7d': 120000 };

export function useDeviceMetrics(workspaceId: string, deviceId: string, window: MetricWindow) {
  const client = useApiClient();
  const mode = useRefreshModeStore((s) => s.mode);
  // Long windows aggregate many heartbeats and should not reload for every live card update.
  const delay = Math.max(interval[window], mode === 'low_data' ? 30000 : 0);
  return useQuery({
    queryKey: [workspaceId, 'observability', 'metrics', deviceId, window],
    enabled: !!workspaceId && !!deviceId,
    queryFn: ({ signal }) =>
      getDeviceMetrics({ client, path: { workspaceId, deviceId }, query: { window }, signal }),
    refetchInterval: mode === 'manual' ? false : delay,
    refetchOnWindowFocus: mode !== 'manual',
    refetchOnReconnect: mode !== 'manual',
    refetchIntervalInBackground: false,
    gcTime: 0,
    retry: false,
  });
}
