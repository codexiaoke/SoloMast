import type { DeviceMetrics } from '@solomast/api-client';
import {
  ResourceTelemetryChart,
  type TelemetrySeries,
} from '../../../../../shared/components/charts/resource-telemetry-chart';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { bytes } from '../../../../devices';

const plots: {
  title: string;
  unit: 'percent' | 'speed' | 'load';
  lines: TelemetrySeries[];
  missing: string;
}[] = [
  {
    title: 'CPU 使用率',
    unit: 'percent',
    lines: [{ key: 'cpu', label: 'CPU', tone: 'indigo' }],
    missing: '等待连续两次 CPU 采样',
  },
  {
    title: '内存使用率',
    unit: 'percent',
    lines: [
      { key: 'memory', label: '物理内存', tone: 'cyan' },
      { key: 'swap', label: '交换空间', tone: 'amber' },
    ],
    missing: '未收到内存数据',
  },
  {
    title: '网络速率',
    unit: 'speed',
    lines: [
      { key: 'rx', label: '接收', tone: 'cyan' },
      { key: 'tx', label: '发送', tone: 'emerald' },
    ],
    missing: '等待连续两次网络采样',
  },
  {
    title: '磁盘读写',
    unit: 'speed',
    lines: [
      { key: 'read', label: '读取', tone: 'indigo' },
      { key: 'write', label: '写入', tone: 'amber' },
    ],
    missing: '未收到磁盘读写数据，请确认设备服务已更新且能读取块设备统计。',
  },
  {
    title: '系统负载',
    unit: 'load',
    lines: [
      { key: 'load1', label: '1 分钟', tone: 'indigo' },
      { key: 'load5', label: '5 分钟', tone: 'cyan' },
      { key: 'load15', label: '15 分钟', tone: 'amber' },
    ],
    missing: '未收到负载数据，请确认设备服务已更新。',
  },
  {
    title: '根分区使用率',
    unit: 'percent',
    lines: [{ key: 'disk', label: '根分区', tone: 'emerald' }],
    missing: '未收到根分区容量数据',
  },
];

const formats = {
  percent: (n: number) => `${Number(n.toFixed(1))}%`,
  speed: (n: number) => (n > 0 && n < 1 ? `${n.toFixed(1)} B/s` : `${bytes(n)}/s`),
  load: (n: number) => n.toFixed(2),
};

export function MetricCharts({ data }: { data: DeviceMetrics }) {
  // New hosts may have only seconds of history. Keep the right edge at panel time even after disconnect.
  const first = data.points[0];
  const start = first
    ? Math.max(data.start, Math.min(first.at, data.end - Math.max(60, data.stepSeconds * 2)))
    : data.start;
  const visible = start - data.start > data.stepSeconds * 2 ? { ...data, start } : data;
  return (
    <div className="grid min-w-0 gap-3 lg:grid-cols-2">
      {plots.map(({ title, unit, lines, missing }) => {
        const available = lines.filter((l) => data.points.some((p) => p.average[l.key] != null));
        return (
          <SurfaceCard key={title} className="min-w-0">
            {available.length ? (
              <ResourceTelemetryChart
                title={title}
                data={visible}
                series={available}
                format={formats[unit]}
                ceiling={unit === 'percent' ? 100 : undefined}
              />
            ) : (
              <>
                <h3 className="text-[13.5px] font-semibold">{title}</h3>
                <p className="grid min-h-44 place-items-center px-6 text-center text-xs leading-5 text-[var(--sm-text-muted)]">
                  {missing}
                </p>
              </>
            )}
          </SurfaceCard>
        );
      })}
    </div>
  );
}
