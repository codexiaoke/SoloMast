import { useNavigate } from '@tanstack/react-router';

import { PageShell } from '../../../../shared/components/layout/page-shell';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import { LogCenterView } from './sections/log-center-view';
import type { ObservabilityTab } from './use-observability-page';

const VIEW_TITLES: Record<ObservabilityTab, string> = {
  metrics: '主机监控',
  logs: '日志中心',
  backups: '备份恢复',
};

const VIEW_DESC: Record<ObservabilityTab, string> = {
  metrics: '节点 CPU、内存与延迟指标采集尚未接入后端。',
  logs: '实时脱敏日志流与检索尚未接入后端。',
  backups: '数据库快照、对象存储备份与一键恢复尚未接入后端。',
};

export interface ObservabilityHubPageProps {
  initialTab?: ObservabilityTab;
}

/** Routes observability tabs to connected log/backup centers or pending metrics placeholder. */
export function ObservabilityHubPage({ initialTab = 'metrics' }: ObservabilityHubPageProps) {
  const navigate = useNavigate();

  if (initialTab === 'logs') {
    return <LogCenterView />;
  }

  const title = VIEW_TITLES[initialTab];
  return (
    <PageShell title={title}>
      <NotConnectedState
        title={`${title}暂未接入`}
        description={VIEW_DESC[initialTab]}
        actionLabel="查看操作时间线"
        onAction={() => void navigate({ to: '/timeline', search: {} })}
      />
    </PageShell>
  );
}
