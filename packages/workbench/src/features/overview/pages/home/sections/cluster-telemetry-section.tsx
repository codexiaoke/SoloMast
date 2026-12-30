import type { HealthResponse } from '@solomast/api-client';

import type {
  DailyActivityPoint,
  DeviceNode,
  HostResourcePoint,
  LatencyPoint,
} from '../../../../../core/workbench-store';
import { ActivityBarChart } from '../../../../../shared/components/charts/activity-bar-chart';
import { LatencyPulseChart } from '../../../../../shared/components/charts/latency-pulse-chart';
import { ResourceTelemetryChart } from '../../../../../shared/components/charts/resource-telemetry-chart';
import { ServerIcon, SparkIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, StatusDot } from '../../../../../shared/components/ui/badge';
import {
  SectionHeader,
  SegmentedControl,
  SurfaceCard,
} from '../../../../../shared/components/ui/surface-card';
import { healthTone } from '../../../model/status';
import type { TelemetryChartTab } from '../use-home-page';

const CHART_TABS = [
  { id: 'latency' as const, label: '24h 集群延迟' },
  { id: 'activity' as const, label: '7 日操作分布' },
  { id: 'resources' as const, label: '2C2G 负载监控' },
];

export interface ClusterTelemetrySectionProps {
  chartTab: TelemetryChartTab;
  onChartTabChange: (tab: TelemetryChartTab) => void;
  devices: readonly DeviceNode[];
  latencySeries: readonly LatencyPoint[];
  dailyActivity: readonly DailyActivityPoint[];
  hostResources: readonly HostResourcePoint[];
  panelHealth: HealthResponse | undefined;
  healthLoading: boolean;
  onSelectAlertEvent: (eventId: string) => void;
  onSelectActivityDay: (day: string | null) => void;
}

/** Interactive observability chart deck paired with live mTLS cluster node tiles. */
export function ClusterTelemetrySection({
  chartTab,
  onChartTabChange,
  devices,
  latencySeries,
  dailyActivity,
  hostResources,
  panelHealth,
  healthLoading,
  onSelectAlertEvent,
  onSelectActivityDay,
}: ClusterTelemetrySectionProps) {
  const apiTone = healthTone(panelHealth?.status);

  return (
    <SurfaceCard className="flex flex-col gap-4">
      <SectionHeader
        title="集群可观测与负载趋势"
        subtitle="悬停或点击图表节点可定位异常事件与历史操作明细"
        badge={
          <Badge tone={apiTone}>
            <SparkIcon size={11} />
            {healthLoading
              ? '检测主面板…'
              : panelHealth
                ? `主面板 ${panelHealth.status} · ${panelHealth.version}`
                : '演示遥测流'}
          </Badge>
        }
        action={
          <SegmentedControl
            ariaLabel="切换可观测图表视图"
            value={chartTab}
            options={CHART_TABS}
            onChange={onChartTabChange}
          />
        }
      />

      {chartTab === 'latency' ? (
        <LatencyPulseChart data={latencySeries} onSelectAlertEvent={onSelectAlertEvent} />
      ) : null}

      {chartTab === 'activity' ? (
        <ActivityBarChart data={dailyActivity} onSelectDay={onSelectActivityDay} />
      ) : null}

      {chartTab === 'resources' ? <ResourceTelemetryChart data={hostResources} /> : null}

      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 xl:grid-cols-4">
        {devices.map((device) => {
          const dotTone =
            device.status === 'online' ? 'ok' : device.status === 'warn' ? 'warn' : 'neutral';
          return (
            <div
              key={device.id}
              className="flex flex-col gap-1 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-2.5"
            >
              <div className="flex items-center justify-between gap-2">
                <span className="inline-flex min-w-0 items-center gap-1.5 text-[12px] font-semibold text-[var(--sm-text)]">
                  <StatusDot tone={dotTone} pulse={device.status === 'online'} />
                  <span className="truncate">{device.name}</span>
                </span>
                <span className="sm-mono shrink-0 text-[10.5px] text-[var(--sm-text-muted)]">
                  {device.cpuLabel}
                </span>
              </div>
              <div className="flex items-start gap-1.5 text-[11px] leading-[1.45] text-[var(--sm-text-muted)]">
                <ServerIcon size={11} className="mt-0.5 shrink-0 opacity-75" />
                <span>
                  {device.role} · {device.note}
                </span>
              </div>
            </div>
          );
        })}
      </div>
    </SurfaceCard>
  );
}
