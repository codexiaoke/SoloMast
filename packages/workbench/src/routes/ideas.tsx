import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';

import { IdeaPoolPage } from '../features/ideas';
import { rootRoute } from './__root';

const ideasSearchSchema = z.object({
  selectedId: z.string().optional(),
});

/** Thin route for the Idea Pool split workbench with Zod-validated search params. */
export const ideasRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/ideas',
  validateSearch: (search) => ideasSearchSchema.parse(search),
  component: function IdeasRoutePage() {
    const { selectedId } = ideasRoute.useSearch();
    return <IdeaPoolPage initialIdeaId={selectedId} />;
  },
});
