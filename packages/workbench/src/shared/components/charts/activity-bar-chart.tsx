import { useState } from 'react';

import type { DailyActivityPoint } from '../../../core/workbench-store';
import { cn } from '../../lib/cn';
import { computeActivityTotals } from './chart-math';

const WIDTH = 960;
const HEIGHT = 152;
const PAD_LEFT = 32;
const PAD_RIGHT = 14;
const PAD_TOP = 12;
const PAD_BOTTOM = 24;

export interface ActivityBarChartProps {
  data: readonly DailyActivityPoint[];
  /** Currently selected day filter (e.g. '12-29'), or null when viewing all days. */
  selectedDay?: string | null;
  /** Optional click callback enabling interactive day filtering on the Timeline page. */
  onSelectDay?: (day: string | null) => void;
  className?: string;
}

/** Compact interactive 7-day stacked bar chart for workspace activity. */
export function ActivityBarChart({
  data,
  selectedDay = null,
  onSelectDay,
  className,
}: ActivityBarChartProps) {
  const [hoveredIndex, setHoveredIndex] = useState<number>(Math.max(0, data.length - 1));
  const totals = computeActivityTotals(data);
  const maxScale = Math.max(5, Math.ceil(totals.maxDayTotal / 5) * 5);
  const plotW = WIDTH - PAD_LEFT - PAD_RIGHT;
  const plotH = HEIGHT - PAD_TOP - PAD_BOTTOM;
  const baselineY = HEIGHT - PAD_BOTTOM;
  const slotW = data.length > 0 ? plotW / data.length : plotW;
  const barW = Math.min(40, Math.max(18, slotW * 0.36));

  const inspected =
    (selectedDay ? data.find((d) => d.day === selectedDay) : undefined) ??
    data[hoveredIndex] ??
    data[0];

  const yTicks = [0, Math.round(maxScale / 2), maxScale];

  return (
    <div className={cn('flex flex-col gap-2', className)}>
      <div className="flex flex-wrap items-center justify-between gap-2 text-[11.5px]">
        <div className="flex flex-wrap items-center gap-3 text-[var(--sm-text-muted)]">
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-[2px] bg-[var(--sm-chart-emerald)]" />
            项目与配置 <strong className="sm-mono text-[var(--sm-text)]">{totals.deploys}</strong>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-[2px] bg-[var(--sm-chart-indigo)]" />
            想法与调研{' '}
            <strong className="sm-mono text-[var(--sm-text)]">{totals.agentReports}</strong>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-[2px] bg-[var(--sm-chart-amber)]" />
            安全与访问 <strong className="sm-mono text-[var(--sm-text)]">{totals.approvals}</strong>
          </span>
        </div>

        {inspected ? (
          <div className="flex flex-wrap items-center gap-2 text-[11px] text-[var(--sm-text-muted)]">
            <span className="sm-mono font-medium text-[var(--sm-text)]">{inspected.day}</span>
            <span className="sm-mono">
              共 {inspected.deploys + inspected.agentReports + inspected.approvals} 条
            </span>
            {selectedDay && onSelectDay ? (
              <button
                type="button"
                onClick={() => onSelectDay(null)}
                className="cursor-pointer rounded bg-[var(--sm-bg-pill)] px-2 py-0.5 text-[11px] text-[var(--sm-text)] hover:bg-[var(--sm-bg-selected)]"
              >
                清除日期
              </button>
            ) : null}
          </div>
        ) : null}
      </div>

      <div className="relative rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-2 py-1.5">
        <svg
          viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
          role="img"
          aria-label="近 7 日工作区活动分布柱状图"
          className="h-[144px] w-full overflow-visible"
        >
          <title>近 7 日工作区活动分布柱状图</title>
          {yTicks.map((tick) => {
            const y = PAD_TOP + (1 - tick / maxScale) * plotH;
            return (
              <g key={tick}>
                <line
                  x1={PAD_LEFT}
                  y1={y}
                  x2={WIDTH - PAD_RIGHT}
                  y2={y}
                  stroke="var(--sm-chart-grid)"
                  strokeDasharray={tick === 0 ? undefined : '3 3'}
                />
                <text
                  x={PAD_LEFT - 6}
                  y={y + 3}
                  textAnchor="end"
                  fill="var(--sm-text-muted)"
                  fontSize="10"
                  className="sm-mono"
                >
                  {tick}
                </text>
              </g>
            );
          })}

          {data.map((day, index) => {
            const cx = PAD_LEFT + slotW * (index + 0.5);
            const x = cx - barW / 2;
            const deployH = (day.deploys / maxScale) * plotH;
            const agentH = (day.agentReports / maxScale) * plotH;
            const approvalH = (day.approvals / maxScale) * plotH;
            const yDeploy = baselineY - deployH;
            const yAgent = yDeploy - agentH;
            const yApproval = yAgent - approvalH;
            const isSelected = selectedDay === day.day;
            const isHovered = index === hoveredIndex;

            return (
              <g key={day.day}>
                <rect
                  x={cx - slotW * 0.42}
                  y={PAD_TOP}
                  width={slotW * 0.84}
                  height={plotH}
                  rx={6}
                  fill={isSelected || isHovered ? 'var(--sm-bg-hover)' : 'transparent'}
                  stroke={isSelected ? 'var(--sm-tint-indigo-border)' : 'none'}
                />
                <rect
                  x={x}
                  y={yDeploy}
                  width={barW}
                  height={Math.max(0, deployH)}
                  rx={2}
                  fill="var(--sm-chart-emerald)"
                />
                <rect
                  x={x}
                  y={yAgent}
                  width={barW}
                  height={Math.max(0, agentH - 1)}
                  rx={2}
                  fill="var(--sm-chart-indigo)"
                />
                <rect
                  x={x}
                  y={yApproval}
                  width={barW}
                  height={Math.max(0, approvalH - 1)}
                  rx={2}
                  fill="var(--sm-chart-amber)"
                />
                <text
                  x={cx}
                  y={HEIGHT - 6}
                  textAnchor="middle"
                  fill={isSelected || isHovered ? 'var(--sm-text)' : 'var(--sm-text-muted)'}
                  fontSize="10"
                  fontWeight={isSelected || isHovered ? 600 : 400}
                  className="sm-mono"
                >
                  {day.day}
                </text>
              </g>
            );
          })}
        </svg>

        <div
          className="absolute inset-y-1.5 left-[3.5%] right-[1.5%] grid"
          style={{ gridTemplateColumns: `repeat(${Math.max(1, data.length)}, minmax(0, 1fr))` }}
        >
          {data.map((day, index) => {
            const isSelected = selectedDay === day.day;
            return (
              <button
                key={`bar-hit-${day.day}`}
                type="button"
                aria-pressed={onSelectDay ? isSelected : undefined}
                aria-label={`${day.day}：项目与配置 ${day.deploys}，想法与调研 ${day.agentReports}，安全与访问 ${day.approvals}`}
                onMouseEnter={() => setHoveredIndex(index)}
                onFocus={() => setHoveredIndex(index)}
                onClick={() => {
                  setHoveredIndex(index);
                  if (onSelectDay) onSelectDay(isSelected ? null : day.day);
                }}
                className={cn(
                  'h-full w-full rounded bg-transparent',
                  onSelectDay && 'cursor-pointer',
                )}
              />
            );
          })}
        </div>
      </div>
    </div>
  );
}
