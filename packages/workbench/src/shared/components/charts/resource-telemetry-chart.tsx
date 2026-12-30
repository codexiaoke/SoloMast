import { useId, useState } from 'react';

import type { HostResourcePoint } from '../../../core/workbench-store';
import { cn } from '../../lib/cn';
import {
  buildAreaPath,
  buildLinePath,
  type ChartBounds,
  computeResourcePeak,
  projectPoint,
} from './chart-math';

const BOUNDS: ChartBounds = {
  width: 960,
  height: 184,
  padLeft: 42,
  padRight: 20,
  padTop: 16,
  padBottom: 28,
};

const Y_TICKS = [0, 40, 80, 100] as const;
const PROTECTION_THRESHOLD = 80;

export interface ResourceTelemetryChartProps {
  data: readonly HostResourcePoint[];
  hostLabel?: string;
  className?: string;
}

/** Interactive 2C2G single-host CPU & memory line chart with 80% adaptive protection guard. */
export function ResourceTelemetryChart({
  data,
  hostLabel = 'hk-vps-01 · 2C2G',
  className,
}: ResourceTelemetryChartProps) {
  const cpuGradId = useId();
  const [activeIndex, setActiveIndex] = useState<number>(Math.max(0, data.length - 1));
  const [showCpu, setShowCpu] = useState(true);
  const [showMem, setShowMem] = useState(true);

  const baselineY = BOUNDS.height - BOUNDS.padBottom;
  const peak = computeResourcePeak(data, PROTECTION_THRESHOLD);
  const cpuCoords = data.map((p, i) => projectPoint(i, data.length, p.cpuPct, 100, BOUNDS));
  const memCoords = data.map((p, i) => projectPoint(i, data.length, p.memPct, 100, BOUNDS));
  const thresholdY = projectPoint(0, 2, PROTECTION_THRESHOLD, 100, BOUNDS).y;

  const activePoint = data[activeIndex] ?? data[0];
  const activeCpu = cpuCoords[activeIndex];
  const activeMem = memCoords[activeIndex];

  return (
    <div className={cn('flex flex-col gap-2.5', className)}>
      <div className="flex flex-wrap items-center justify-between gap-2 text-[11.5px]">
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            aria-pressed={showCpu}
            onClick={() => setShowCpu((prev) => !prev || !showMem)}
            className={cn(
              'inline-flex min-h-[24px] cursor-pointer items-center gap-1.5 rounded-[6px] border px-2 text-[11px] font-medium transition-opacity',
              showCpu
                ? 'border-[var(--sm-tint-cyan-border)] bg-[var(--sm-tint-cyan-bg)] text-[var(--sm-tint-cyan-fg)]'
                : 'border-[var(--sm-hairline)] bg-transparent text-[var(--sm-text-muted)] opacity-60',
            )}
          >
            <span className="h-2 w-2 rounded-full bg-[var(--sm-chart-cyan)]" />
            CPU 峰值 {peak.peakCpuPct}%
          </button>
          <button
            type="button"
            aria-pressed={showMem}
            onClick={() => setShowMem((prev) => !prev || !showCpu)}
            className={cn(
              'inline-flex min-h-[24px] cursor-pointer items-center gap-1.5 rounded-[6px] border px-2 text-[11px] font-medium transition-opacity',
              showMem
                ? 'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]'
                : 'border-[var(--sm-hairline)] bg-transparent text-[var(--sm-text-muted)] opacity-60',
            )}
          >
            <span className="h-2 w-2 rounded-full bg-[var(--sm-chart-indigo)]" />
            内存峰值 {peak.peakMemPct}%
          </button>
          <span className="text-[11px] text-[var(--sm-text-muted)]">
            {hostLabel} · 距 80% 保护线余量{' '}
            <strong className="sm-mono text-[var(--sm-text)]">{peak.headroomPct}%</strong>
          </span>
        </div>

        {activePoint ? (
          <div className="sm-mono flex items-center gap-2.5 rounded-[6px] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1 text-[11px]">
            <span className="text-[var(--sm-text-muted)]">{activePoint.time}</span>
            {showCpu ? (
              <span className="text-[var(--sm-tint-cyan-fg)]">CPU {activePoint.cpuPct}%</span>
            ) : null}
            {showMem ? (
              <span className="text-[var(--sm-tint-indigo-fg)]">MEM {activePoint.memPct}%</span>
            ) : null}
          </div>
        ) : null}
      </div>

      <div className="relative rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-2 py-2">
        <svg
          viewBox={`0 0 ${BOUNDS.width} ${BOUNDS.height}`}
          role="img"
          aria-label="单机 2C2G 资源占用与 80% 自适应保护线监控图"
          className="h-[184px] w-full overflow-visible"
        >
          <title>单机 2C2G CPU 与内存负载监控图</title>
          <defs>
            <linearGradient id={cpuGradId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="var(--sm-chart-cyan)" stopOpacity="0.22" />
              <stop offset="100%" stopColor="var(--sm-chart-cyan)" stopOpacity="0.01" />
            </linearGradient>
          </defs>

          {Y_TICKS.map((tick) => {
            const y = projectPoint(0, 2, tick, 100, BOUNDS).y;
            const isGuard = tick === PROTECTION_THRESHOLD;
            return (
              <g key={tick}>
                <line
                  x1={BOUNDS.padLeft}
                  y1={y}
                  x2={BOUNDS.width - BOUNDS.padRight}
                  y2={y}
                  stroke={isGuard ? 'var(--sm-chart-amber)' : 'var(--sm-chart-grid)'}
                  strokeOpacity={isGuard ? 0.65 : 1}
                  strokeDasharray={isGuard ? '5 3' : tick === 0 ? undefined : '3 3'}
                />
                <text
                  x={BOUNDS.padLeft - 6}
                  y={y + 3}
                  textAnchor="end"
                  fill={isGuard ? 'var(--sm-tint-amber-fg)' : 'var(--sm-text-muted)'}
                  fontSize="10"
                  className="sm-mono"
                >
                  {tick}%
                </text>
              </g>
            );
          })}

          <text
            x={BOUNDS.width - BOUNDS.padRight - 2}
            y={thresholdY - 4}
            textAnchor="end"
            fill="var(--sm-tint-amber-fg)"
            fontSize="9.5"
          >
            80% 保护线（自动降级并发）
          </text>

          {showCpu ? (
            <>
              <path d={buildAreaPath(cpuCoords, baselineY)} fill={`url(#${cpuGradId})`} />
              <path
                d={buildLinePath(cpuCoords)}
                fill="none"
                stroke="var(--sm-chart-cyan)"
                strokeWidth="2"
                strokeLinecap="round"
              />
            </>
          ) : null}

          {showMem ? (
            <path
              d={buildLinePath(memCoords)}
              fill="none"
              stroke="var(--sm-chart-indigo)"
              strokeWidth="2"
              strokeLinecap="round"
            />
          ) : null}

          {activeCpu ? (
            <line
              x1={activeCpu.x}
              y1={BOUNDS.padTop}
              x2={activeCpu.x}
              y2={baselineY}
              stroke="var(--sm-hairline-strong)"
              strokeDasharray="2 2"
            />
          ) : null}

          {showCpu && activeCpu ? (
            <circle
              cx={activeCpu.x}
              cy={activeCpu.y}
              r={4.5}
              fill="var(--sm-chart-cyan)"
              stroke="var(--sm-bg-stage)"
              strokeWidth={1.8}
            />
          ) : null}

          {showMem && activeMem ? (
            <circle
              cx={activeMem.x}
              cy={activeMem.y}
              r={4.5}
              fill="var(--sm-chart-indigo)"
              stroke="var(--sm-bg-stage)"
              strokeWidth={1.8}
            />
          ) : null}

          {data.map((point, index) => {
            const coord = cpuCoords[index];
            if (!coord) return null;
            const selected = index === activeIndex;
            return (
              <text
                key={point.time}
                x={coord.x}
                y={BOUNDS.height - 8}
                textAnchor="middle"
                fill={selected ? 'var(--sm-text)' : 'var(--sm-text-muted)'}
                fontSize="10"
                fontWeight={selected ? 600 : 400}
                className="sm-mono"
              >
                {point.time}
              </text>
            );
          })}
        </svg>

        <div
          className="absolute inset-y-2 left-[4.4%] right-[2%] grid"
          style={{ gridTemplateColumns: `repeat(${Math.max(1, data.length)}, minmax(0, 1fr))` }}
        >
          {data.map((point, index) => (
            <button
              key={`res-hit-${point.time}`}
              type="button"
              aria-label={`${point.time} CPU ${point.cpuPct}%，内存 ${point.memPct}%`}
              onMouseEnter={() => setActiveIndex(index)}
              onFocus={() => setActiveIndex(index)}
              onClick={() => setActiveIndex(index)}
              className="h-full w-full cursor-pointer rounded bg-transparent"
            />
          ))}
        </div>
      </div>
    </div>
  );
}
