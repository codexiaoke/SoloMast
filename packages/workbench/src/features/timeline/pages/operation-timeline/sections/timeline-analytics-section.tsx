import type { DailyActivityPoint } from '../../../../../core/workbench-store';
import { ActivityBarChart } from '../../../../../shared/components/charts/activity-bar-chart';
import { SearchIcon } from '../../../../../shared/components/icons/glyphs';
import { SegmentedControl } from '../../../../../shared/components/ui/surface-card';
import type { TimelinePerspective } from '../use-timeline-page';

const PERSPECTIVES: ReadonlyArray<{ id: TimelinePerspective; label: string }> = [
  { id: 'all', label: '全部' },
  { id: 'approval', label: '想法与调研' },
  { id: 'deploy', label: '项目与记忆' },
  { id: 'security', label: 'AI 与密钥' },
  { id: 'device', label: '任务与系统' },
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

/** Compact 7-day activity overview paired with a single clean filter bar. */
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
    <div className="space-y-3">
      <ActivityBarChart data={dailyActivity} selectedDay={selectedDay} onSelectDay={onSelectDay} />

      <div className="flex flex-col gap-2.5 lg:flex-row lg:items-center lg:justify-between">
        <div className="flex flex-wrap items-center gap-2.5">
          <SegmentedControl
            ariaLabel="按类别筛选时间线"
            value={perspective}
            onChange={onPerspectiveChange}
            options={PERSPECTIVES}
          />
          <span className="text-[11.5px] text-[var(--sm-text-muted)]">共 {matchedCount} 条</span>
        </div>

        <div className="sm-input-shell flex w-full items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 lg:w-64">
          <SearchIcon size={13} className="shrink-0 text-[var(--sm-text-muted)]" />
          <input
            type="text"
            value={query}
            onChange={(event) => onQueryChange(event.target.value)}
            placeholder="搜索操作记录…"
            aria-label="搜索操作时间线"
            className="sm-bare-input h-8 w-full border-0 bg-transparent text-[12.5px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
          />
        </div>
      </div>
    </div>
  );
}
