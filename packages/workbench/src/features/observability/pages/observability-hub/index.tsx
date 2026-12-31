import { useNavigate } from '@tanstack/react-router';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import type { MetricWindow } from '../../api/use-observability';
import { HostMonitor } from './host-monitor';
import type { ObservabilityTab } from './use-observability-page';

export interface ObservabilityHubPageProps {
  initialTab?: ObservabilityTab;
  host?: string;
  window?: MetricWindow;
}

export function ObservabilityHubPage({
  initialTab = 'metrics',
  host,
  window = '15m',
}: ObservabilityHubPageProps) {
  const navigate = useNavigate();
  if (initialTab === 'metrics') return <HostMonitor host={host} window={window} />;
  const logs = initialTab === 'logs';
  const title = logs ? '日志中心' : '备份恢复';
  return (
    <PageShell title={title}>
      <NotConnectedState
        title={`${title}暂未接入`}
        description={
          logs
            ? '实时脱敏日志流与检索尚未接入后端。'
            : '数据库快照、对象存储备份与一键恢复尚未接入后端。'
        }
        actionLabel="查看操作时间线"
        onAction={() => void navigate({ to: '/timeline', search: {} })}
      />
    </PageShell>
  );
}
