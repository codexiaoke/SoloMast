import type { DeviceHost, DeviceMetrics } from '@solomast/api-client';
import { ServerIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import {
  EmptyState,
  SegmentedControl,
  SurfaceCard,
} from '../../../../shared/components/ui/surface-card';
import { bytes, DeviceState, percent, sampleTime, uptime } from '../../../devices';
import type { MetricWindow } from '../../api/use-observability';
import { MetricCharts } from './sections/metric-charts';
import { useHostMonitor } from './use-observability-page';

const windows = [
  { id: '15m', label: '15 分钟' },
  { id: '1h', label: '1 小时' },
  { id: '6h', label: '6 小时' },
  { id: '24h', label: '24 小时' },
  { id: '7d', label: '7 天' },
] as const;
const muted = 'text-xs text-[var(--sm-text-muted)]';

export function HostMonitor({ host, window }: { host?: string; window: MetricWindow }) {
  const { inventory, hosts, device, history, select, openDevice, refresh } = useHostMonitor(
    host,
    window,
  );
  const ready = device && !inventory.isError;
  return (
    <PageShell
      title="主机监控"
      actions={
        <>
          {ready && (
            <Button variant="ghost" onClick={() => openDevice('overview')}>
              设备详情
            </Button>
          )}
          {ready && device.online && !device.paused && (
            <Button variant="secondary" onClick={() => openDevice('processes')}>
              查看进程
            </Button>
          )}
          <Button
            variant="secondary"
            disabled={inventory.isFetching || history.isFetching}
            onClick={refresh}
          >
            刷新
          </Button>
        </>
      }
    >
      {inventory.isError ? (
        <p role="alert" className={muted}>
          无法读取主机，请检查网络和工作空间所有者权限。
        </p>
      ) : inventory.isPending ? (
        <p className={muted}>正在读取主机…</p>
      ) : !device ? (
        <div className="flex flex-col items-center gap-3 py-20 text-center">
          <ServerIcon size={32} className="text-[var(--sm-text-muted)]" />
          <h2 className="text-sm font-semibold">
            {host ? '当前工作空间中找不到此主机' : '尚未接入主机'}
          </h2>
          <p className={muted}>
            {host
              ? '设备可能已解除绑定，或属于其他工作空间。'
              : '接入 Linux 主机后，可在这里查看资源用量和历史趋势。'}
          </p>
          {hosts.length ? (
            <Button onClick={() => select(undefined, window)}>查看其他主机</Button>
          ) : (
            <Button onClick={() => openDevice()}>前往服务器与设备</Button>
          )}
        </div>
      ) : (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2">
              <PopoverSelect
                ariaLabel="监控主机"
                value={device.id}
                className="max-w-[min(18rem,72vw)] [&>button]:max-w-[100%]"
                options={hosts.map((d) => ({
                  id: d.id,
                  label: d.host || d.id,
                  description: [d.local ? '面板本机' : '远端设备', d.addresses[0] || d.id].join(
                    ' · ',
                  ),
                }))}
                onChange={(id) => select(id, window)}
              />
              <DeviceState device={device} />
              {device.lastSeen && (
                <span className={muted}>
                  {device.online ? '已运行' : '上次运行'} {uptime(device.uptime)}
                </span>
              )}
            </div>
            <span className={muted}>
              {device.lastSeen ? '最近采集 ' : ''}
              {sampleTime(device)}
            </span>
          </div>
          {device.lastSeen && <Current device={device} />}
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
              <h2 className="text-sm font-semibold">历史趋势</h2>
              {history.data && !history.isError && <Precision history={history.data} />}
            </div>
            <SegmentedControl
              ariaLabel="时间范围"
              value={window}
              options={windows}
              onChange={(range) => select(device.id, range)}
            />
          </div>
          {history.isError ? (
            <p role="alert" className={muted}>
              无法读取监控历史，请刷新重试。
            </p>
          ) : history.isPending ? (
            <p className={muted}>正在加载监控数据…</p>
          ) : !history.data.points.length ? (
            <EmptyState
              title="这段时间没有采样记录"
              description={
                device.online
                  ? '请等待设备上报，或选择更长的时间范围。'
                  : '主机已离线，可选择更长的时间范围查看历史记录。'
              }
            />
          ) : (
            <MetricCharts key={device.id + window} data={history.data} />
          )}
        </>
      )}
    </PageShell>
  );
}

function Precision({ history }: { history: DeviceMetrics }) {
  const { stepSeconds: step, points } = history;
  const last = points.at(-1);
  if (!last) return null;
  const gaps = points.some((p) => p.gap) || history.end - last.at > 15;
  const interval = step < 60 ? `${step} 秒` : `${step / 60} 分钟`;
  return (
    <span className={muted}>
      {step === 5 ? '5 秒采样' : `每 ${interval} 均值`} ·{' '}
      {points.reduce((n, p) => n + p.samples, 0).toLocaleString()} 个样本
      {gaps && <span className="ml-2 text-[var(--sm-tint-amber-fg)]">采样有中断</span>}
    </span>
  );
}

function Current({ device: d }: { device: DeviceHost }) {
  const speed = (n: number) => (n >= 0 && d.cpu >= 0 && d.memory > 0 ? `${bytes(n)}/s` : '—');
  const stats = [
    ['CPU', d.memory > 0 ? percent(d.cpu) : '—', d.cores ? `${d.cores} 个逻辑核心` : '—'],
    [
      '内存',
      percent(d.memory - d.available, d.memory),
      d.memory ? `${bytes(d.memory - d.available)} / ${bytes(d.memory)}` : '—',
    ],
    [
      '根分区',
      percent(d.disk - d.free, d.disk),
      d.disk ? `可用 ${bytes(d.free)} / ${bytes(d.disk)}` : '—',
    ],
    ['网络接收', speed(d.rx), `发送 ${speed(d.tx)}`],
  ];
  return (
    <SurfaceCard padded={false}>
      {!d.online && (
        <div className="border-b border-[var(--sm-hairline)] px-4 py-2 text-xs text-[var(--sm-tint-amber-fg)]">
          主机已离线，以下为上次采集值。
        </div>
      )}
      <dl className="grid grid-cols-2 gap-y-4 py-4 lg:grid-cols-4">
        {stats.map(([label, value, note]) => (
          <div
            key={label}
            className="min-w-0 px-3 sm:px-4 even:border-l lg:[&:not(:first-child)]:border-l border-[var(--sm-hairline)]"
          >
            <dt className={muted}>{label}</dt>
            <dd className="mt-1 text-lg sm:text-xl font-semibold tracking-tight tabular-nums">
              {value}
            </dd>
            <dd className={`mt-1 tabular-nums ${muted}`}>{note}</dd>
          </div>
        ))}
      </dl>
    </SurfaceCard>
  );
}
