import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  type DailyActivityPoint,
  readWorkbenchDataset,
  type TimelineEventRecord,
  updateWorkbenchDataset,
} from '../../../core/workbench-store';
import { timelineKeys } from './query-keys';

export interface TimelineFeedPayload {
  events: TimelineEventRecord[];
  dailyActivity: DailyActivityPoint[];
}

/** Fetches workspace-scoped causal operation timeline records and 7-day cadence series. */
export function useTimelineFeed(workspaceId: string) {
  return useQuery<TimelineFeedPayload>({
    queryKey: timelineKeys.feed(workspaceId),
    queryFn: async () => {
      const data = readWorkbenchDataset();
      return { events: data.timeline, dailyActivity: data.dailyActivity };
    },
  });
}

/** Retries only a failed or inspectable notification step without re-running deployment work. */
export function useRetryNotificationStep(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ eventId, stepName }: { eventId: string; stepName: string }) => {
      updateWorkbenchDataset((draft) => {
        const event = draft.timeline.find((e) => e.id === eventId);
        const step = event?.chain.find((c) => c.step === stepName);
        if (!step) return;
        step.status = 'ok';
        step.time = '刚刚';
        step.detail = '已单独重投飞书通知成功（幂等去重，未重复执行部署）';
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: timelineKeys.feed(workspaceId) });
    },
  });
}
