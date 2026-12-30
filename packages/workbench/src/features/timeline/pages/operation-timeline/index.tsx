import { PageShell } from '../../../../shared/components/layout/page-shell';
import { CausalFeedSection } from './sections/causal-feed-section';
import { TimelineAnalyticsSection } from './sections/timeline-analytics-section';
import { useTimelinePage } from './use-timeline-page';

export interface OperationTimelinePageProps {
  initialDay?: string;
  initialFocusEventId?: string;
}

/** Clean, scannable operation timeline pairing a compact 7-day activity chart with date-grouped rows. */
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
  } = useTimelinePage(initialDay, initialFocusEventId);

  return (
    <PageShell title="操作时间线">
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
      />

      {events.length > 0 && selectedDay ? (
        <p className="text-center text-[11.5px] text-[var(--sm-text-muted)]">
          当前仅显示 {selectedDay} 当日记录，点击图表上方「清除日期」可查看全部。
        </p>
      ) : null}
    </PageShell>
  );
}
