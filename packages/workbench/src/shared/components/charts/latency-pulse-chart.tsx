import { useId, useState } from 'react';

import type { LatencyPoint } from '../../../core/workbench-store';
import { cn } from '../../lib/cn';
import {
  buildAreaPath,
  buildLinePath,
  type ChartBounds,
  computeLatencyStats,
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

const Y_TICKS = [0, 30, 60, 90] as const;
const MAX_Y = 100;

export interface LatencyPulseChartProps {
  data: readonly LatencyPoint[];
  /** Invoked when a user clicks an annotated alert node to inspect the root event. */
  onSelectAlertEvent?: (eventId: string) => void;
  className?: string;
}

/** Interactive 24-hour cluster latency area chart with shaded anomaly window and crosshair readout. */
export function LatencyPulseChart({ data, onSelectAlertEvent, className }: LatencyPulseChartProps) {
  const gradId = useId();
  const defaultIndex = Math.max(
    0,
    data.findIndex((item) => item.alert),
  );
  const [activeIndex, setActiveIndex] = useState<number>(
    data.length > 0 ? (defaultIndex >= 0 ? defaultIndex : data.length - 1) : 0,
  );

  const stats = computeLatencyStats(data);
  const baselineY = BOUNDS.height - BOUNDS.padBottom;
  const coords = data.map((point, index) =>
    projectPoint(index, data.length, point.ms, MAX_Y, BOUNDS),
  );
  const linePath = buildLinePath(coords);
  const areaPath = buildAreaPath(coords, baselineY);
  const activePoint = data[activeIndex] ?? data[0];
  const activeCoord = coords[activeIndex] ?? coords[0];

  return (
    <div className={cn('flex flex-col gap-2.5', className)}>
      <div className="flex flex-wrap items-center justify-between gap-2 text-[11.5px]">
        <div className="flex flex-wrap items-center gap-3">
          <span className="inline-flex items-center gap-1.5 text-[var(--sm-text)]">
            <span className="h-2 w-2 rounded-full bg-[var(--sm-chart-emerald)]" />
            <span>均延迟</span>
            <strong className="sm-mono font-semibold">{stats.avgMs} ms</strong>
          </span>
          <span className="text-[var(--sm-text-muted)]">
            当前 <strong className="sm-mono text-[var(--sm-text)]">{stats.latestMs} ms</strong>
          </span>
          <span className="text-[var(--sm-text-muted)]">
            峰值{' '}
            <strong className="sm-mono text-[var(--sm-tint-coral-fg)]">{stats.maxMs} ms</strong>
          </span>
        </div>

        {activePoint ? (
          <div className="flex flex-wrap items-center gap-2 rounded-[6px] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1">
            <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">
              {activePoint.label}
            </span>
            <span
              className={cn(
                'sm-mono text-[11.5px] font-semibold',
                activePoint.alert
                  ? 'text-[var(--sm-tint-coral-fg)]'
                  : 'text-[var(--sm-chart-emerald)]',
              )}
            >
              {activePoint.ms} ms
            </span>
            {activePoint.note ? (
              <span className="text-[11px] text-[var(--sm-text-muted)]">{activePoint.note}</span>
            ) : null}
            {activePoint.eventId && onSelectAlertEvent ? (
              <button
                type="button"
                onClick={() => onSelectAlertEvent(activePoint.eventId ?? '')}
                className="inline-flex min-h-[24px] cursor-pointer items-center rounded bg-[var(--sm-tint-coral-bg)] px-2 text-[10.5px] font-medium text-[var(--sm-tint-coral-fg)] hover:brightness-110"
              >
                定位事件
              </button>
            ) : null}
          </div>
        ) : null}
      </div>

      <div className="relative rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-2 py-2">
        <svg
          viewBox={`0 0 ${BOUNDS.width} ${BOUNDS.height}`}
          role="img"
          aria-label="集群过去 24 小时延迟与异常波动趋势图"
          className="h-[184px] w-full overflow-visible"
        >
          <title>集群过去 24 小时延迟趋势图</title>
          <defs>
            <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="var(--sm-chart-emerald)" stopOpacity="0.28" />
              <stop offset="100%" stopColor="var(--sm-chart-emerald)" stopOpacity="0.01" />
            </linearGradient>
          </defs>

          {Y_TICKS.map((tick) => {
            const y = projectPoint(0, 2, tick, MAX_Y, BOUNDS).y;
            return (
              <g key={tick}>
                <line
                  x1={BOUNDS.padLeft}
                  y1={y}
                  x2={BOUNDS.width - BOUNDS.padRight}
                  y2={y}
                  stroke="var(--sm-chart-grid)"
                  strokeDasharray={tick === 0 ? undefined : '3 3'}
                />
                <text
                  x={BOUNDS.padLeft - 6}
                  y={y + 3}
                  textAnchor="end"
                  fill="var(--sm-text-muted)"
                  fontSize="10"
                  className="sm-mono"
                >
                  {tick}ms
                </text>
              </g>
            );
          })}

          {data.map((point, index) => {
            const coord = coords[index];
            if (!point.alert || !coord) return null;
            return (
              <rect
                key={`alert-band-${point.label}`}
                x={coord.x - 24}
                y={BOUNDS.padTop}
                width={48}
                height={baselineY - BOUNDS.padTop}
                rx={5}
                fill="var(--sm-chart-alert-bg)"
              />
            );
          })}

          {areaPath ? <path d={areaPath} fill={`url(#${gradId})`} /> : null}
          {linePath ? (
            <path
              d={linePath}
              fill="none"
              stroke="var(--sm-chart-emerald)"
              strokeWidth="2"
              strokeLinecap="round"
            />
          ) : null}

          {activeCoord ? (
            <line
              x1={activeCoord.x}
              y1={BOUNDS.padTop}
              x2={activeCoord.x}
              y2={baselineY}
              stroke="var(--sm-hairline-strong)"
              strokeDasharray="2 2"
            />
          ) : null}

          {data.map((point, index) => {
            const coord = coords[index];
            if (!coord) return null;
            const isSelected = index === activeIndex;
            const dotColor = point.alert ? 'var(--sm-chart-alert)' : 'var(--sm-chart-emerald)';
            return (
              <g key={point.label}>
                <circle
                  cx={coord.x}
                  cy={coord.y}
                  r={isSelected ? 5 : point.alert ? 4 : 2.8}
                  fill={dotColor}
                  stroke="var(--sm-bg-stage)"
                  strokeWidth={isSelected ? 2 : 1.2}
                />
                <text
                  x={coord.x}
                  y={BOUNDS.height - 8}
                  textAnchor="middle"
                  fill={isSelected ? 'var(--sm-text)' : 'var(--sm-text-muted)'}
                  fontSize="10"
                  fontWeight={isSelected ? 600 : 400}
                  className="sm-mono"
                >
                  {point.label}
                </text>
              </g>
            );
          })}
        </svg>

        <div
          className="absolute inset-y-2 left-[4.4%] right-[2%] grid"
          style={{ gridTemplateColumns: `repeat(${Math.max(1, data.length)}, minmax(0, 1fr))` }}
        >
          {data.map((point, index) => (
            <button
              key={`hit-${point.label}`}
              type="button"
              aria-label={`${point.label} 集群延迟 ${point.ms} 毫秒${point.note ? `，${point.note}` : ''}`}
              onMouseEnter={() => setActiveIndex(index)}
              onFocus={() => setActiveIndex(index)}
              onClick={() => {
                setActiveIndex(index);
                if (point.eventId && onSelectAlertEvent) {
                  onSelectAlertEvent(point.eventId);
                }
              }}
              className="h-full w-full cursor-pointer rounded bg-transparent"
            />
          ))}
        </div>
      </div>
    </div>
  );
}
