import { useNavigate } from '@tanstack/react-router';
import { useDesktopBridge } from '../../../../core/desktop-context';
import { useWorkspace } from '../../../../core/workspace-context';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import { useLocalDaemon } from '../../../../shared/hooks/use-local-daemon';
import { LocalConnections } from '../../components/local-connections';
import { AppStore } from './apps/app-store';
import { Runtimes } from './hosting/runtime';
import type { View } from './hosting/website-model';
import { Websites } from './hosting/websites';
import { TopologyPage } from './topology';

export type InfrastructureTab = View | 'apps' | 'runtimes' | 'frp' | 'topology' | 'drift';
const placeholders = {
  drift: ['配置漂移', '配置文件漂移检测与恢复尚未接入后端。'],
} as const;

export interface InfrastructureHubPageProps {
  initialTab?: InfrastructureTab;
  resource?: string;
  appId?: string;
}

/** Routes website and runtime management to their workspace-owned records. */
export function InfrastructureHubPage({
  initialTab = 'apps',
  resource,
  appId,
}: InfrastructureHubPageProps) {
  const navigate = useNavigate();
  const { workspace } = useWorkspace();
  if (initialTab === 'apps') return <AppStore />;
  if (initialTab === 'runtimes') return <Runtimes key={workspace.id} />;
  if (initialTab === 'frp') return <NetworkView key={workspace.id} />;
  if (initialTab === 'topology') return <TopologyPage key={workspace.id} focus={resource} />;
  if (initialTab !== 'drift')
    return (
      <Websites
        key={workspace.id + initialTab}
        view={initialTab}
        resource={resource}
        appId={appId}
      />
    );
  const [title, description] = placeholders[initialTab];
  return (
    <PageShell title={title}>
      <NotConnectedState
        title={`${title}暂未接入`}
        description={description}
        actionLabel="返回概览"
        onAction={() => void navigate({ to: '/' })}
      />
    </PageShell>
  );
}

function NetworkView() {
  const desktop = useDesktopBridge();
  const status = useLocalDaemon(desktop);
  const navigate = useNavigate();
  if (!desktop)
    return (
      <PageShell title="内网穿透与虚拟组网">
        <NotConnectedState
          title="请在桌面端管理本机连接"
          description="在 SoloMast 桌面端打开「运维 → 内网穿透」，可发布临时预览或连接已授权的虚拟网络。网页版暂未接入远程管理。"
        />
      </PageShell>
    );
  return (
    <PageShell
      title="内网穿透与虚拟组网"
      description="这里管理当前电脑的连接。授权来自本机配置，切换工作空间不会改变连接。"
      actions={
        <Button
          size="sm"
          variant="secondary"
          onClick={() => void navigate({ to: '/settings', search: { tab: 'desktop' } })}
        >
          客户端设置
        </Button>
      }
    >
      <LocalConnections desktop={desktop} status={status.data} />
    </PageShell>
  );
}
