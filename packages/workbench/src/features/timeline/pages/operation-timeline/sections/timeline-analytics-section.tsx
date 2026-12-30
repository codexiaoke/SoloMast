import type { DailyActivityPoint } from '../../../../../core/workbench-store';
import { ActivityBarChart } from '../../../../../shared/components/charts/activity-bar-chart';
import { SearchIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import {
  SectionHeader,
  SegmentedControl,
  SurfaceCard,
} from '../../../../../shared/components/ui/surface-card';
import type { TimelinePerspective } from '../use-timeline-page';

const PERSPECTIVES: ReadonlyArray<{ id: TimelinePerspective; label: string }> = [
  { id: 'all', label: '全部视角' },
  { id: 'approval', label: '审批决策' },
  { id: 'deploy', label: '构建与发布' },
  { id: 'device', label: '设备与隧道' },
  { id: 'security', label: '权限与安全' },
];

export interface TimelineAnalyticsSectionProps {
  dailyActivity: readonly DailyActivityPoint[];
  selectedDay: string | null;
  onSelectDay: (day: string | null) => void;
  perspective: TimelinePerspective;
  onPerspectiveChange: (next: TimelinePerspective) => void;
  query: string;
  onQueryChange: (next: string) => void;
  matchedCount: number;
}

/** Interactive 7-day stacked cadence chart coupled with perspective tabs and audit search. */
export function TimelineAnalyticsSection({
  dailyActivity,
  selectedDay,
  onSelectDay,
  perspective,
  onPerspectiveChange,
  query,
  onQueryChange,
  matchedCount,
}: TimelineAnalyticsSectionProps) {
  return (
    <SurfaceCard className="space-y-4">
      <SectionHeader
        title="近 7 日操作密度与因果筛选"
        subtitle="点击柱状图中的任意日期，可联动筛选下方的脱敏审计因果流"
        badge={<Badge tone="neutral">命中 {matchedCount} 条事件</Badge>}
      />

      <ActivityBarChart data={dailyActivity} selectedDay={selectedDay} onSelectDay={onSelectDay} />

      <div className="flex flex-col gap-2.5 border-t border-[var(--sm-hairline)] pt-3 lg:flex-row lg:items-center lg:justify-between">
        <SegmentedControl
          ariaLabel="按审计视角筛选时间线"
          value={perspective}
          onChange={onPerspectiveChange}
          options={PERSPECTIVES}
        />

        <div className="sm-input-shell flex w-full items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 py-1.5 lg:w-72">
          <SearchIcon size={13} className="shrink-0 text-[var(--sm-text-muted)]" />
          <input
            type="text"
            value={query}
            onChange={(event) => onQueryChange(event.target.value)}
            placeholder="搜索操作编号、设备、项目或脱敏载荷…"
            aria-label="搜索操作时间线"
            className="sm-bare-input min-h-[26px] w-full border-0 bg-transparent text-[12px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
          />
        </div>
      </div>
    </SurfaceCard>
  );
}
