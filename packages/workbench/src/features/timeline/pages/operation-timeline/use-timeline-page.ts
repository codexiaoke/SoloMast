import { useEffect, useMemo, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { useRetryNotificationStep, useTimelineFeed } from '../../api/use-timeline';

export type TimelinePerspective = 'all' | 'approval' | 'deploy' | 'device' | 'security';

/** Orchestrates operation timeline perspectives, interactive day filtering, and notification retries. */
export function useTimelinePage(initialDay?: string, initialFocusEventId?: string) {
  const { workspace } = useWorkspace();
  const showToast = useToastStore((s) => s.show);

  const [perspective, setPerspective] = useState<TimelinePerspective>('all');
  const [selectedDay, setSelectedDay] = useState<string | null>(initialDay ?? null);
  const [focusEventId, setFocusEventId] = useState<string | null>(initialFocusEventId ?? null);
  const [query, setQuery] = useState('');

  // Sync URL-driven day or focused anomaly event when navigated from Overview latency/activity charts.
  useEffect(() => {
    setSelectedDay(initialDay ?? null);
    setFocusEventId(initialFocusEventId ?? null);
  }, [initialDay, initialFocusEventId]);

  const feed = useTimelineFeed(workspace.id);
  const retryNotification = useRetryNotificationStep(workspace.id);

  const events = feed.data?.events ?? [];
  const dailyActivity = feed.data?.dailyActivity ?? [];

  const filteredEvents = useMemo(() => {
    const q = query.trim().toLowerCase();
    return events.filter((event) => {
      if (perspective !== 'all' && event.type !== perspective) return false;
      if (selectedDay && !event.dateGroup.includes(selectedDay)) return false;
      if (!q) return true;
      return `${event.title} ${event.opId} ${event.projectName} ${event.device} ${event.actor} ${event.redactedPayload}`
        .toLowerCase()
        .includes(q);
    });
  }, [events, perspective, selectedDay, query]);

  const handleRetryNotification = (eventId: string, stepName: string) => {
    retryNotification.mutate(
      { eventId, stepName },
      { onSuccess: () => showToast('已仅针对通知节点发起单独重投，未触发任何部署动作') },
    );
  };

  return {
    events,
    filteredEvents,
    dailyActivity,
    perspective,
    setPerspective,
    selectedDay,
    setSelectedDay,
    focusEventId,
    clearFocusEvent: () => setFocusEventId(null),
    query,
    setQuery,
    handleRetryNotification,
  };
}
