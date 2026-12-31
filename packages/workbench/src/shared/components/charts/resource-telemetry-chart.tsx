import type { DeviceMetricPoint, DeviceMetrics, DeviceMetricValues } from '@solomast/api-client';
import { useId, useMemo, useState } from 'react';
import { telemetrySegments } from './chart-math';

/** TelemetrySeries carries one independently observable host measurement. */
export interface TelemetrySeries {
  key: keyof DeviceMetricValues;
  label: string;
  tone: 'indigo' | 'cyan' | 'emerald' | 'amber';
}

interface ChartProps {
  data: DeviceMetrics;
  title: string;
  series: TelemetrySeries[];
  format: (value: number) => string;
  ceiling?: number;
}

const color = (line: TelemetrySeries) => `var(--sm-chart-${line.tone})`;
const muted = 'text-[11px] text-[var(--sm-text-muted)]';
const pad = (n: number) => String(n).padStart(2, '0');
function stamp(at: number, span: number, detail = false) {
  const d = new Date(at * 1000);
  const date = `${pad(d.getMonth() + 1)}/${pad(d.getDate())}`;
  const time = `${pad(d.getHours())}:${pad(d.getMinutes())}`;
  if (detail) return `${date} ${time}:${pad(d.getSeconds())}`;
  if (span < 300) return `${time}:${pad(d.getSeconds())}`;
  return span >= 4 * 86400 ? date : time;
}

/** ResourceTelemetryChart preserves elapsed time, disconnected intervals and isolated points. */
export function ResourceTelemetryChart({ title, data, series, format, ceiling }: ChartProps) {
  const id = useId();
  const [cursor, seek] = useState<number>();
  const [hidden, hide] = useState<string[]>([]);
  const { start, end, points } = data;
  const span = end - start;
  const active = points.find((p) => p.at === cursor);
  const lines = useMemo(() => {
    const visible = series.filter((l) => !hidden.includes(l.key));
    return visible.length ? visible : series;
  }, [series, hidden]);
  const peak = Math.max(0, ...lines.flatMap((l) => points.map((p) => p.maximum[l.key] ?? 0)));
  const max = ceiling ?? Math.max(1, peak * 1.1);
  const paths = useMemo(
    () => lines.map((line) => ({ line, ...telemetrySegments(data, line.key, max) })),
    [data, lines, max],
  );
  const primary = lines[0];
  if (!primary) return null;
  const position = active ? (100 * (active.at - start)) / span : 0;
  const description =
    active &&
    lines
      .map((l) => {
        const v = active.average[l.key];
        return ` ${l.label} ${v == null ? '—' : format(v)}`;
      })
      .join('');
  function hover(ratio: number) {
    const time = start + ratio * span;
    const nearest = points.reduce<DeviceMetricPoint | undefined>(
      (prev, p) => (!prev || Math.abs(p.at - time) < Math.abs(prev.at - time) ? p : prev),
      undefined,
    );
    // A pointer in a long outage must not pick an arbitrarily distant value.
    seek(nearest && Math.abs(nearest.at - time) <= data.stepSeconds * 2 ? nearest.at : undefined);
  }
  return (
    <div className="tabular-nums">
      <div className="flex flex-wrap items-baseline justify-between gap-1">
        <h3 className="text-[13.5px] font-semibold">{title}</h3>
        <span className={muted}>
          峰值 <strong className="font-medium text-[var(--sm-text)]">{format(peak)}</strong>
        </span>
      </div>
      <div className="mt-2 flex min-h-5 flex-wrap items-center gap-x-4 gap-y-1">
        {series.map((line) => {
          const selected = lines.includes(line);
          const value = (active ?? points.at(-1))?.average[line.key];
          return (
            <button
              key={line.key}
              type="button"
              aria-pressed={selected}
              disabled={selected && lines.length === 1}
              onClick={() =>
                hide(selected ? [...hidden, line.key] : hidden.filter((k) => k !== line.key))
              }
              className={`inline-flex items-center gap-1.5 text-xs enabled:cursor-pointer ${!selected ? 'opacity-50 line-through' : ''}`}
            >
              <span className="h-0.5 w-3 rounded" style={{ backgroundColor: color(line) }} />
              <span className="text-[var(--sm-text-muted)]">{line.label}</span>
              {value == null ? '—' : format(value)}
            </button>
          );
        })}
      </div>
      <div className="mt-4 flex gap-2">
        <div
          className={`flex h-32 shrink-0 flex-col justify-between text-right leading-none ${muted}`}
        >
          {[max, max / 2, 0].map((n) => (
            <span key={n}>{n === 0 ? '0' : format(n)}</span>
          ))}
        </div>
        <div className="min-w-0 flex-1 pt-1.5">
          <div className="relative h-[calc(8rem-0.75rem)] has-[:focus-visible]:outline has-[:focus-visible]:outline-[var(--sm-accent-solid)]">
            <svg
              viewBox="0 0 500 100"
              preserveAspectRatio="none"
              role="img"
              aria-label={title}
              className="h-full w-full overflow-visible"
            >
              <title>{title}</title>
              <defs>
                <linearGradient id={id} x1="0" y1="0" x2="0" y2="1">
                  <stop stopColor={color(primary)} stopOpacity=".17" />
                  <stop offset="100%" stopColor={color(primary)} stopOpacity=".015" />
                </linearGradient>
              </defs>
              {[0, 25, 50, 75, 100].map((y) => (
                <path
                  key={y}
                  d={`M0 ${y}H500`}
                  stroke="var(--sm-chart-grid)"
                  strokeDasharray={y === 100 ? undefined : '3 3'}
                />
              ))}
              {paths.map(({ line, stroke, area, dots }, i) => (
                <g key={line.key}>
                  {!i && <path d={area} fill={`url(#${id})`} />}
                  <path
                    d={stroke}
                    fill="none"
                    stroke={color(line)}
                    vectorEffect="non-scaling-stroke"
                    strokeWidth="1.75"
                    strokeLinejoin="round"
                    strokeLinecap="round"
                  />
                  {dots.map((p) => (
                    <circle key={p.x} cx={p.x} cy={p.y} r="2.4" fill={color(line)} />
                  ))}
                </g>
              ))}
            </svg>
            <input
              type="range"
              aria-label={`查看${title}采样`}
              aria-valuetext={active ? stamp(active.at, span, true) + description : '选择采样时间'}
              min={start}
              max={end}
              value={active?.at ?? end}
              className="absolute inset-0 h-full w-full cursor-crosshair opacity-0"
              onChange={(e) => hover((Number(e.target.value) - start) / span)}
              onKeyDown={(e) => {
                const dir =
                  e.key === 'ArrowLeft' || e.key === 'ArrowDown'
                    ? -1
                    : e.key === 'ArrowRight' || e.key === 'ArrowUp'
                      ? 1
                      : 0;
                if (!dir && e.key !== 'Home' && e.key !== 'End') return;
                e.preventDefault();
                const next = (active ? points.indexOf(active) : points.length - 1) + dir;
                const at =
                  e.key === 'Home'
                    ? 0
                    : e.key === 'End'
                      ? points.length - 1
                      : Math.max(0, Math.min(points.length - 1, next));
                seek(points[at]?.at);
              }}
              onPointerMove={(e) => {
                const box = e.currentTarget.getBoundingClientRect();
                hover((e.clientX - box.left) / box.width);
              }}
              onPointerLeave={() => seek(undefined)}
              onFocus={() => seek(points.at(-1)?.at)}
              onBlur={() => seek(undefined)}
            />
            {active && (
              <>
                <div
                  className="pointer-events-none absolute inset-y-0 w-px bg-[var(--sm-text-muted)]"
                  style={{ left: `${position}%` }}
                >
                  {lines.map((l) => {
                    const v = active.average[l.key];
                    return v == null ? null : (
                      <i
                        key={l.key}
                        className="absolute h-2 w-2 -translate-x-1/2 -translate-y-1/2 rounded-full border border-[var(--sm-bg-stage)]"
                        style={{ top: `${100 - (v * 100) / max}%`, background: color(l) }}
                      />
                    );
                  })}
                </div>
                <div
                  className="pointer-events-none absolute -top-4 z-10 w-max max-w-full rounded-lg border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] px-3 py-2 text-[11px] shadow-lg"
                  style={{ left: `${position}%`, transform: `translateX(-${position}%)` }}
                >
                  <p className={muted}>
                    {stamp(active.at, span, true)} · {active.samples} 次
                  </p>
                  {lines.map((l) => {
                    const v = active.average[l.key],
                      lo = active.minimum[l.key],
                      hi = active.maximum[l.key];
                    return (
                      <p key={l.key} className="mt-1">
                        {l.label} {v == null ? '—' : format(v)}{' '}
                        {lo != null && hi != null && lo !== hi && (
                          <span className={muted}>
                            （{format(lo)} – {format(hi)}）
                          </span>
                        )}
                      </p>
                    );
                  })}
                  {active.gap && <p className="text-[var(--sm-tint-amber-fg)]">采样有中断</p>}
                </div>
              </>
            )}
          </div>
          <div className={`mt-2 flex justify-between ${muted}`}>
            {(span < 300 ? [0, 0.5, 1] : [0, 0.25, 0.5, 0.75, 1]).map((t) => (
              <span key={t}>{stamp(start + t * span, span)}</span>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
