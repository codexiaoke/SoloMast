import type { DeviceHost } from '@solomast/api-client';
import { SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { bytes, muted, percent, uptime } from './display';

export function Overview({ d }: { d: DeviceHost }) {
  const cpu = d.samples.map((p) => p.cpu);
  const mem = d.samples.map((p) => p.memory);
  const net = d.samples.map((p) => p.rx);
  const sent = d.samples.map((p) => p.tx);
  const maxNet = Math.max(1024, ...net, ...sent);
  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {[
          ['CPU', percent(d.cpu), `${d.cores} 个逻辑核心`],
          [
            '内存',
            percent(d.memory - d.available, d.memory),
            `${bytes(d.memory - d.available)} / ${bytes(d.memory)}`,
          ],
          ['根分区', percent(d.disk - d.free, d.disk), `可用 ${bytes(d.free)} / ${bytes(d.disk)}`],
          [
            '运行时间',
            `${Math.floor(d.uptime / 86400)} 天`,
            uptime(d.uptime).split(' ').slice(2).join(' '),
          ],
        ].map(([title, value, note]) => (
          <SurfaceCard key={title}>
            <p className={muted}>{title}</p>
            <strong className="my-1.5 block text-[22px] font-semibold tabular-nums tracking-tight">
              {value}
            </strong>
            <p className={muted}>{note}</p>
          </SurfaceCard>
        ))}
      </div>
      <div className="grid gap-3 lg:grid-cols-2">
        <Trend d={d} title="资源使用率" lines={[cpu, mem]} labels={['CPU', '内存']} max={100} />
        <Trend
          d={d}
          title="网络速率"
          lines={[net, sent]}
          labels={[`接收 ${bytes(d.rx)}/s`, `发送 ${bytes(d.tx)}/s`]}
          max={maxNet}
        />
      </div>
      <SurfaceCard>
        <h2 className="mb-3 font-semibold">主机信息</h2>
        <dl className="grid grid-cols-1 gap-x-8 gap-y-3 md:grid-cols-2">
          {(
            [
              ['操作系统', d.system],
              ['处理器架构', d.arch],
              ['网卡地址', d.addresses.join(' · ') || '—'],
              ['设备标识', d.id],
            ] as const
          ).map(([label, value]) => (
            <div key={label} className="flex min-w-0 gap-5">
              <dt className={`w-20 shrink-0 ${muted}`}>{label}</dt>
              <dd className="break-all">{value}</dd>
            </div>
          ))}
        </dl>
      </SurfaceCard>
    </div>
  );
}
function Trend({
  d,
  title,
  lines,
  labels,
  max,
}: {
  d: DeviceHost;
  title: string;
  lines: number[][];
  labels: string[];
  max: number;
}) {
  const colors = ['var(--sm-accent-solid)', '#19b68c'];
  const time = (t: number) => new Date(t * 1000).toLocaleTimeString('zh-CN', { hour12: false });
  const first = d.samples[0],
    last = d.samples.at(-1);
  return (
    <SurfaceCard>
      <div className="flex flex-wrap items-center gap-3">
        <h2 className="mr-auto font-semibold">{title}</h2>
        {labels.map((l, i) => (
          <span key={l} className={`flex items-center gap-1.5 ${muted}`}>
            <i className="h-2 w-2 rounded-full" style={{ background: colors[i] }} />
            {l}
          </span>
        ))}
      </div>
      {first && last && first !== last ? (
        <div className="mt-5 flex gap-2">
          <div className={`flex h-32 flex-col justify-between text-right ${muted}`}>
            {[max, max / 2, 0].map((n) => (
              <span key={n}>{max === 100 ? `${n}%` : bytes(n)}</span>
            ))}
          </div>
          <div className="min-w-0 flex-1 pt-2">
            <svg
              viewBox="0 0 400 110"
              preserveAspectRatio="none"
              className="h-28 w-full"
              role="img"
              aria-label={title}
            >
              <title>{title}</title>
              {[0, 27.5, 55, 82.5, 110].map((y) => (
                <path key={y} d={`M0 ${y}H400`} stroke="var(--sm-hairline)" strokeDasharray="3 3" />
              ))}
              {lines.map((points, i) => (
                <polyline
                  key={colors[i]}
                  fill="none"
                  vectorEffect="non-scaling-stroke"
                  strokeWidth="1.8"
                  strokeLinejoin="round"
                  stroke={colors[i]}
                  points={points
                    .map((n, x) => `${(x * 400) / (points.length - 1)},${109 - (108 * n) / max}`)
                    .join(' ')}
                />
              ))}
            </svg>
            <div className={`mt-2 flex justify-between ${muted}`}>
              <span>{time(first.at)}</span>
              <span>{time(last.at)}</span>
            </div>
          </div>
        </div>
      ) : (
        <p className="py-14 text-center">等待连续采样…</p>
      )}
    </SurfaceCard>
  );
}
