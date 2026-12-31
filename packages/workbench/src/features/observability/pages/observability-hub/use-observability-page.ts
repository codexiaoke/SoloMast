import { useNavigate } from '@tanstack/react-router';
import { useWorkspace } from '../../../../core/workspace-context';
import { useDeviceInventory } from '../../../devices';
import { type MetricWindow, useDeviceMetrics } from '../../api/use-observability';

export type ObservabilityTab = 'metrics' | 'logs' | 'backups';
export type LogLevelFilter = 'ALL' | 'INFO' | 'WARN' | 'ERROR';

export function useHostMonitor(host: string | undefined, window: MetricWindow) {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const inventory = useDeviceInventory(workspace.id, true);
  const hosts = inventory.data?.items ?? [];
  // An explicit deep link must never silently show another machine after revocation.
  const device = host ? hosts.find((d) => d.id === host) : hosts[0];
  const history = useDeviceMetrics(
    workspace.id,
    inventory.isError ? '' : (device?.id ?? ''),
    window,
  );
  const select = (id: string | undefined, range: MetricWindow) =>
    void navigate({
      to: '/observability',
      search: { tab: 'metrics', host: id, window: range },
      replace: true,
    });
  const openDevice = (tab?: 'processes' | 'overview') =>
    void navigate({ to: '/devices', search: { host: tab ? device?.id : undefined, tab } });
  const refresh = () => {
    void inventory.refetch();
    if (device && !inventory.isError) void history.refetch();
  };
  return { inventory, hosts, device, history, select, openDevice, refresh };
}
