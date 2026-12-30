import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { CausalFeedSection } from './sections/causal-feed-section';
import { TimelineAnalyticsSection } from './sections/timeline-analytics-section';
import { useTimelinePage } from './use-timeline-page';

export interface OperationTimelinePageProps {
  initialDay?: string;
  initialFocusEventId?: string;
}

/** Operation timeline page coupling 7-day cadence analytics with redacted causal audit trails. */
export function OperationTimelinePage({
  initialDay,
  initialFocusEventId,
}: OperationTimelinePageProps) {
  const {
    events,
    filteredEvents,
    dailyActivity,
    perspective,
    setPerspective,
    selectedDay,
    setSelectedDay,
    focusEventId,
    clearFocusEvent,
    query,
    setQuery,
    handleRetryNotification,
  } = useTimelinePage(initialDay, initialFocusEventId);

  return (
    <PageShell
      eyebrow="脱敏审计 · 因果链路"
      title="操作时间线"
      description="统一归档审批决策、容器发布、设备重连与凭证撤权记录，所有敏感令牌自动脱敏且支持单节点重投。"
      actions={<Badge tone="ok">全部密钥字段已脱敏</Badge>}
    >
      <TimelineAnalyticsSection
        dailyActivity={dailyActivity}
        selectedDay={selectedDay}
        onSelectDay={setSelectedDay}
        perspective={perspective}
        onPerspectiveChange={setPerspective}
        query={query}
        onQueryChange={setQuery}
        matchedCount={filteredEvents.length}
      />

      <CausalFeedSection
        events={filteredEvents}
        focusEventId={focusEventId}
        onClearFocus={clearFocusEvent}
        onRetryNotification={handleRetryNotification}
      />

      {events.length > 0 && selectedDay ? (
        <p className="text-center text-[11.5px] text-[var(--sm-text-muted)]">
          当前仅显示 {selectedDay} 当日审计记录，点击上方图表「清除日期」可恢复完整视图。
        </p>
      ) : null}
    </PageShell>
  );
}
