import { useNavigate } from '@tanstack/react-router';

import { PageShell } from '../../../../shared/components/layout/page-shell';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import { AppStore } from './apps/app-store';
import { Runtimes } from './hosting/runtime';
import type { InfrastructureTab } from './use-infrastructure-page';

const VIEW_TITLES: Record<InfrastructureTab, string> = {
  apps: '应用商店',
  runtimes: '运行环境',
  frp: '网站与 frp',
  domains: '网站与 frp',
  topology: '资源拓扑',
  drift: '配置漂移',
};

const VIEW_DESC: Record<InfrastructureTab, string> = {
  apps: '',
  runtimes: '',
  frp: '内网穿透隧道、站点域名与 HTTPS 证书管理尚未接入后端。',
  domains: '内网穿透隧道、站点域名与 HTTPS 证书管理尚未接入后端。',
  topology: '主机节点、隧道与服务依赖拓扑尚未接入后端。',
  drift: '配置文件漂移检测与恢复尚未接入后端。',
};

export interface InfrastructureHubPageProps {
  initialTab?: InfrastructureTab;
}

/** Hosts built-in applications and the remaining infrastructure entry points. */
export function InfrastructureHubPage({ initialTab = 'apps' }: InfrastructureHubPageProps) {
  const navigate = useNavigate();
  const title = VIEW_TITLES[initialTab];

  if (initialTab === 'runtimes') return <Runtimes />;
  if (initialTab === 'apps') return <AppStore />;
  return (
    <PageShell title={title}>
      <NotConnectedState
        title={`${title}暂未接入`}
        description={VIEW_DESC[initialTab]}
        actionLabel="返回概览"
        onAction={() => void navigate({ to: '/' })}
      />
    </PageShell>
  );
}
