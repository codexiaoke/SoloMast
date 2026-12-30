import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { OperationTimelinePage } from '../features/timeline';
import { rootRoute } from './__root';

const timelineSearchSchema = z.object({
  day: z.string().optional(),
  focusEventId: z.string().optional(),
});

/** Thin route for the Operation Timeline audit stream with Zod search validation. */
export const timelineRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/timeline',
  validateSearch: (search) => timelineSearchSchema.parse(search),
  component: function TimelineRoutePage() {
    const { day, focusEventId } = timelineRoute.useSearch();
    return <OperationTimelinePage initialDay={day} initialFocusEventId={focusEventId} />;
  },
});
