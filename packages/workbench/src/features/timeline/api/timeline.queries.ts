import {
  listTimelineEvents,
  type SoloMastApiClient,
  type TimelineEvent,
} from '@solomast/api-client';
import { queryOptions } from '@tanstack/react-query';

import { timelineKeys } from './query-keys';

/** TanStack Query v5 options factory for workspace-scoped operation timeline events. */
export function timelineEventsQueryOptions(client: SoloMastApiClient, workspaceId: string) {
  return queryOptions<TimelineEvent[]>({
    queryKey: timelineKeys.feed(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listTimelineEvents({
        client,
        path: { workspaceId },
        query: { limit: 100 },
        signal,
      });
      return res.items;
    },
  });
}
