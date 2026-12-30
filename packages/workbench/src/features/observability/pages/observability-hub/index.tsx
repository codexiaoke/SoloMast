import { LatencyPulseChart } from '../../../../shared/components/charts/latency-pulse-chart';
import { ResourceTelemetryChart } from '../../../../shared/components/charts/resource-telemetry-chart';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { PreviewDataBanner } from '../../../../shared/components/ui/preview-banner';
import {
  SectionHeader,
  SegmentedControl,
  SurfaceCard,
} from '../../../../shared/components/ui/surface-card';
import { BackupsPanel, LogsPanel } from './sections/logs-backups-section';
import { type ObservabilityTab, useObservabilityPage } from './use-observability-page';

const VIEW_TITLES: Record<ObservabilityTab, string> = {
  metrics: '主机监控',
  logs: '日志中心',
  backups: '备份恢复',
};

export interface ObservabilityHubPageProps {
  initialTab?: ObservabilityTab;
}

/** Focused monitoring, redacted log reader, and backup views driven by the L2 sidebar. */
export function ObservabilityHubPage({ initialTab = 'metrics' }: ObservabilityHubPageProps) {
  const {
    tab,
    logLevel,
    setLogLevel,
    logQuery,
    setLogQuery,
    latencySeries,
    hostResources,
    logs,
    filteredLogs,
    backups,
    collectionMode,
    handleCollectionMode,
    handleBackup,
  } = useObservabilityPage(initialTab);

  return (
    <PageShell
      title={VIEW_TITLES[tab]}
      actions={
        tab === 'metrics' ? (
          <SegmentedControl
            ariaLabel="切换采集精度模式"
            value={collectionMode}
            onChange={handleCollectionMode}
            options={[
              { id: 'compact', label: '精简（60s）' },
              { id: 'standard', label: '标准（15s）' },
            ]}
          />
        ) : undefined
      }
    >
      <PreviewDataBanner
        milestone="主机指标采集、脱敏实时日志流与 PG/S3 备份恢复将在 M2 & M5（B7 / B14）接入后端"
        detail="当前为预览数据"
      />

      {tab === 'metrics' ? (
        <div className="space-y-4">
          <SurfaceCard className="space-y-3">
            <SectionHeader title="2C2G CPU 与内存负载（80% 自动保护）" />
            <ResourceTelemetryChart data={hostResources} />
          </SurfaceCard>
          <SurfaceCard className="space-y-3">
            <SectionHeader title="24 小时节点与隧道延迟" />
            <LatencyPulseChart data={latencySeries} />
          </SurfaceCard>
        </div>
      ) : null}

      {tab === 'logs' ? (
        <LogsPanel
          allLogs={logs}
          logs={filteredLogs}
          level={logLevel}
          query={logQuery}
          onLevelChange={setLogLevel}
          onQueryChange={setLogQuery}
        />
      ) : null}

      {tab === 'backups' ? <BackupsPanel backups={backups} onCreateBackup={handleBackup} /> : null}
    </PageShell>
  );
}
