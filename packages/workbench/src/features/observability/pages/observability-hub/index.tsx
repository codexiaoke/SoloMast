import type { MetricWindow } from '../../api/use-observability';
import { HostMonitor } from './host-monitor';
import { BackupCenterView } from './sections/backup-center-view';
import { LogCenterView } from './sections/log-center-view';
import type { ObservabilityTab } from './use-observability-page';

export interface ObservabilityHubPageProps {
  initialTab?: ObservabilityTab;
  host?: string;
  window?: MetricWindow;
}

/** Keep inactive views unmounted so only the selected tab polls the panel. */
export function ObservabilityHubPage({
  initialTab = 'metrics',
  host,
  window = '15m',
}: ObservabilityHubPageProps) {
  if (initialTab === 'metrics') return <HostMonitor host={host} window={window} />;
  if (initialTab === 'logs') return <LogCenterView />;
  return <BackupCenterView />;
}
