import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { OperationsCenterPage } from '../features/operations';
import { rootRoute } from './__root';

const operationsSearchSchema = z.object({
  tab: z.enum(['approvals', 'tasks']).optional().default('approvals'),
  selectedId: z.string().optional(),
});

/** Thin route for the Approvals & Background Tasks split workbench. */
export const operationsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/operations',
  validateSearch: (search) => operationsSearchSchema.parse(search),
  component: function OperationsRoutePage() {
    const { tab, selectedId } = operationsRoute.useSearch();
    return <OperationsCenterPage initialTab={tab} initialSelectedId={selectedId} />;
  },
});
