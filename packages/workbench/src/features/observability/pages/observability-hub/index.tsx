import { useNavigate } from '@tanstack/react-router';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import type { MetricWindow } from '../../api/use-observability';
import { HostMonitor } from './host-monitor';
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
  const navigate = useNavigate();
  if (initialTab === 'metrics') return <HostMonitor host={host} window={window} />;
  if (initialTab === 'logs') return <LogCenterView />;
  return (
    <PageShell title="备份恢复">
      <NotConnectedState
        title="备份恢复暂未接入"
        description="数据库快照、对象存储备份与一键恢复尚未接入后端。"
        actionLabel="查看操作时间线"
        onAction={() => void navigate({ to: '/timeline', search: {} })}
      />
    </PageShell>
  );
}
