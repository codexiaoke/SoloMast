import { useWorkspace } from '../../../../core/workspace-context';
import { AppStore } from './apps/app-store';
import { DriftPage } from './drift';
import { Runtimes } from './hosting/runtime';
import type { View } from './hosting/website-model';
import { Websites } from './hosting/websites';
import { NetworkView } from './network';
import { TopologyPage } from './topology';

export type InfrastructureTab = View | 'apps' | 'runtimes' | 'frp' | 'topology' | 'drift';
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
  const { workspace } = useWorkspace();
  if (initialTab === 'apps') return <AppStore />;
  if (initialTab === 'runtimes') return <Runtimes key={workspace.id} />;
  if (initialTab === 'frp') return <NetworkView key={workspace.id} />;
  if (initialTab === 'topology') return <TopologyPage key={workspace.id} focus={resource} />;
  if (initialTab === 'drift') return <DriftPage key={workspace.id} resource={resource} />;
  return (
    <Websites key={workspace.id + initialTab} view={initialTab} resource={resource} appId={appId} />
  );
}
