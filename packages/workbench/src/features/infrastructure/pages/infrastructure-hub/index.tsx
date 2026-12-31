import { useNavigate } from '@tanstack/react-router';
import { useWorkspace } from '../../../../core/workspace-context';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import { AppStore } from './apps/app-store';
import { Runtimes } from './hosting/runtime';
import type { View } from './hosting/website-model';
import { Websites } from './hosting/websites';
import { NetworkView } from './network';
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
