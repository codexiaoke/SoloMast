import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { OperationsCenterPage } from '../features/operations';
import { rootRoute } from './__root';

const operationsSearchSchema = z.object({
  selectedId: z.string().optional(),
});

/** Thin route for the Background Tasks split workbench. */
export const operationsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/operations',
  validateSearch: (search) => operationsSearchSchema.parse(search),
  component: function OperationsRoutePage() {
    const { selectedId } = operationsRoute.useSearch();
    return <OperationsCenterPage initialSelectedId={selectedId} />;
  },
});
