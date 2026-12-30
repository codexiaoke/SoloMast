import type { TaskStep } from '../../../core/workbench-store';
import { cn } from '../../lib/cn';

export interface ProgressRingProps {
  /** Completion percentage between 0 and 100. */
  value: number;
  tone?: 'ok' | 'warn' | 'accent' | 'error';
  size?: number;
  label?: string;
}

const RING_STROKES: Record<NonNullable<ProgressRingProps['tone']>, string> = {
  ok: 'var(--sm-chart-emerald)',
  warn: 'var(--sm-chart-amber)',
  accent: 'var(--sm-chart-indigo)',
  error: 'var(--sm-chart-alert)',
};

/** Compact circular SVG progress ring displaying numeric task completion without layout shift. */
export function ProgressRing({
  value,
  tone = 'accent',
  size = 40,
  label = '完成进度',
}: ProgressRingProps) {
  const clamped = Math.max(0, Math.min(100, Math.round(value)));
  const stroke = 3.5;
  const radius = (size - stroke) / 2;
  const circumference = 2 * Math.PI * radius;
  const dashOffset = circumference * (1 - clamped / 100);

  return (
    <div
      className="relative inline-flex shrink-0 items-center justify-center"
      style={{ width: size, height: size }}
    >
      <svg
        width={size}
        height={size}
        viewBox={`0 0 ${size} ${size}`}
        role="img"
        aria-label={`${label} ${clamped}%`}
        className="-rotate-90"
      >
        <title>{`${label} ${clamped}%`}</title>
        <circle
          cx={size / 2}
          cy={size / 2}
          r={radius}
          fill="none"
          stroke="var(--sm-hairline-strong)"
          strokeWidth={stroke}
        />
        <circle
          cx={size / 2}
          cy={size / 2}
          r={radius}
          fill="none"
          stroke={RING_STROKES[tone]}
          strokeWidth={stroke}
          strokeLinecap="round"
          strokeDasharray={circumference}
          strokeDashoffset={dashOffset}
        />
      </svg>
      <span className="sm-mono absolute text-[10.5px] font-semibold text-[var(--sm-text)]">
        {clamped}%
      </span>
    </div>
  );
}

const STEP_COLORS: Record<TaskStep['state'], string> = {
  done: 'bg-[var(--sm-chart-emerald)]',
  failed: 'bg-[var(--sm-chart-alert)]',
  active: 'bg-[var(--sm-chart-indigo)]',
  pending: 'bg-[var(--sm-hairline-strong)]',
};

export interface StepSegmentBarProps {
  steps: readonly TaskStep[];
  className?: string;
}

/** Segmented multi-step recovery bar highlighting completed, paused/failed, and remaining phases. */
export function StepSegmentBar({ steps, className }: StepSegmentBarProps) {
  return (
    <fieldset
      aria-label={`任务步骤进度，共 ${steps.length} 步`}
      className={cn('m-0 grid gap-1 border-0 p-0', className)}
      style={{ gridTemplateColumns: `repeat(${Math.max(1, steps.length)}, minmax(0, 1fr))` }}
    >
      {steps.map((step) => (
        <div
          key={step.no}
          title={`第 ${step.no} 步：${step.name}（${step.note}）`}
          className={cn('h-2 rounded-full transition-colors', STEP_COLORS[step.state])}
        />
      ))}
    </fieldset>
  );
}

export interface DistributionSegment {
  id: string;
  label: string;
  count: number;
  tone: 'emerald' | 'indigo' | 'amber' | 'coral' | 'neutral';
}

const DIST_COLORS: Record<DistributionSegment['tone'], string> = {
  emerald: 'bg-[var(--sm-chart-emerald)]',
  indigo: 'bg-[var(--sm-chart-indigo)]',
  amber: 'bg-[var(--sm-chart-amber)]',
  coral: 'bg-[var(--sm-chart-alert)]',
  neutral: 'bg-[var(--sm-text-muted)]',
};

export interface DistributionBarProps {
  segments: readonly DistributionSegment[];
  className?: string;
}

/** Horizontal proportional stacked breakdown bar with tabular count legend. */
export function DistributionBar({ segments, className }: DistributionBarProps) {
  const total = segments.reduce((acc, item) => acc + item.count, 0);

  return (
    <div className={cn('flex flex-col gap-2', className)}>
      <div className="flex h-2 w-full overflow-hidden rounded-full bg-[var(--sm-bg-well)]">
        {segments.map((segment) => {
          if (segment.count <= 0 || total <= 0) return null;
          const pct = (segment.count / total) * 100;
          return (
            <div
              key={segment.id}
              title={`${segment.label}: ${segment.count}`}
              style={{ width: `${pct}%` }}
              className={cn(
                'h-full border-r border-[var(--sm-bg-stage)] last:border-r-0',
                DIST_COLORS[segment.tone],
              )}
            />
          );
        })}
      </div>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-[var(--sm-text-muted)]">
        {segments.map((segment) => (
          <span key={segment.id} className="inline-flex items-center gap-1.5">
            <span className={cn('h-2 w-2 rounded-full', DIST_COLORS[segment.tone])} />
            <span>{segment.label}</span>
            <strong className="sm-mono text-[var(--sm-text)]">{segment.count}</strong>
          </span>
        ))}
      </div>
    </div>
  );
}
