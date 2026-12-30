import { useState } from 'react';

import { TopologyGraph } from '../../../../shared/components/charts/topology-graph';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { DiffViewer } from '../../../../shared/components/ui/diff-viewer';
import { PreviewDataBanner } from '../../../../shared/components/ui/preview-banner';
import {
  SectionHeader,
  SegmentedControl,
  SurfaceCard,
} from '../../../../shared/components/ui/surface-card';
import { AppStorePanel, DomainsPanel } from './sections/domains-apps-section';
import { FrpTunnelsSection } from './sections/frp-tunnels-section';
import { type InfrastructureTab, useInfrastructurePage } from './use-infrastructure-page';

const VIEW_TITLES: Record<InfrastructureTab, string> = {
  apps: '应用商店',
  frp: '网站与 frp',
  domains: '网站与 frp',
  topology: '资源拓扑',
  drift: '配置漂移',
};

export interface InfrastructureHubPageProps {
  initialTab?: InfrastructureTab;
}

/** Focused infrastructure views driven directly by L2 sidebar with zero duplicate tabs. */
export function InfrastructureHubPage({ initialTab = 'apps' }: InfrastructureHubPageProps) {
  const state = useInfrastructurePage(initialTab);
  const [netSubTab, setNetSubTab] = useState<'frp' | 'domains'>(
    initialTab === 'domains' ? 'domains' : 'frp',
  );

  return (
    <PageShell
      title={VIEW_TITLES[state.tab]}
      actions={
        state.tab === 'frp' || state.tab === 'domains' ? (
          <SegmentedControl
            ariaLabel="切换 frp 隧道与站点域名"
            value={netSubTab}
            onChange={setNetSubTab}
            options={[
              { id: 'frp', label: 'frp 中转', count: state.tunnels.length },
              { id: 'domains', label: '域名与 HTTPS', count: state.domains.length },
            ]}
          />
        ) : undefined
      }
    >
      {state.tab === 'apps' ? (
        <div className="space-y-3">
          <PreviewDataBanner
            milestone="主机应用商店、frp 隧道、域名 HTTPS 与漂移检测将在 M2–M3（B6–B10）接入后端"
            detail="当前展示基础设施编排交互预览"
          />
          <AppStorePanel
            apps={state.apps}
            onInstall={state.handleInstallApp}
            onAppAction={state.handleAppAction}
          />
        </div>
      ) : null}

      {state.tab === 'frp' || state.tab === 'domains' ? (
        <div className="space-y-3">
          <PreviewDataBanner
            milestone="frp 隧道与 Caddy 域名证书将在 M3（B9–B10）接入真实后端"
            detail="当前为预览数据"
          />
          {netSubTab === 'frp' ? (
            <FrpTunnelsSection tunnels={state.tunnels} onUpdateTunnel={state.handleUpdateTunnel} />
          ) : (
            <DomainsPanel domains={state.domains} />
          )}
        </div>
      ) : null}

      {state.tab === 'topology' ? (
        <div className="space-y-3">
          <PreviewDataBanner
            milestone="实时节点与服务拓扑图将在 M2–M3（B6–B10）接入后端"
            detail="当前为预览数据"
          />
          <SurfaceCard>
            <TopologyGraph nodes={state.topologyNodes} edges={state.topologyEdges} />
          </SurfaceCard>
        </div>
      ) : null}

      {state.tab === 'drift' ? (
        <div className="space-y-4">
          <PreviewDataBanner
            milestone="配置漂移检测与回正将在 M3（B10）接入后端"
            detail="当前为预览数据"
          />
          {state.drifts.map((drift) => (
            <SurfaceCard key={drift.id} className="space-y-3">
              <SectionHeader
                title={drift.resourceName}
                subtitle={`${drift.source} · ${drift.detectedAt}`}
                badge={
                  <Badge tone={drift.status === 'pending' ? 'warn' : 'ok'}>
                    {drift.status === 'pending'
                      ? '待确认'
                      : drift.status === 'adopted'
                        ? '已采纳'
                        : '已恢复'}
                  </Badge>
                }
                action={
                  drift.status === 'pending' ? (
                    <>
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => state.handleResolveDrift(drift.id, 'restored')}
                      >
                        恢复预期
                      </Button>
                      <Button
                        variant="primary"
                        size="sm"
                        onClick={() => state.handleResolveDrift(drift.id, 'adopted')}
                      >
                        采纳实际
                      </Button>
                    </>
                  ) : null
                }
              />
              <DiffViewer title="SSH 实际配置 vs 面板预期" meta={drift.host} lines={drift.diff} />
            </SurfaceCard>
          ))}
        </div>
      ) : null}
    </PageShell>
  );
}
