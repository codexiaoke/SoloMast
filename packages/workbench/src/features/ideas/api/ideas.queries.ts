import {
  type AiModel,
  type Idea,
  type IdeaCategory,
  type IdeaResearchReport,
  listAiModels,
  listBackgroundTasks,
  listIdeaCategories,
  listIdeaResearchReports,
  listIdeas,
  type SoloMastApiClient,
} from '@solomast/api-client';
import { queryOptions } from '@tanstack/react-query';

import { ideasKeys } from './query-keys';

export interface IdeasListPayload {
  ideas: Idea[];
  runningIdeaIds: string[];
}

/** TanStack Query v5 options factory loading real workspace ideas and active research tasks. */
export function ideasListQueryOptions(client: SoloMastApiClient, workspaceId: string) {
  return queryOptions<IdeasListPayload>({
    queryKey: ideasKeys.list(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const [ideasRes, tasksRes] = await Promise.all([
        listIdeas({ client, path: { workspaceId }, query: { limit: 100 }, signal }),
        listBackgroundTasks({
          client,
          path: { workspaceId },
          query: { kind: 'research', limit: 50 },
          signal,
        }),
      ]);
      const runningIdeaIds = tasksRes.items
        .filter((t) => (t.status === 'queued' || t.status === 'running') && Boolean(t.ideaId))
        .map((t) => t.ideaId as string);

      return {
        ideas: ideasRes.items,
        runningIdeaIds,
      };
    },
  });
}

/** TanStack Query v5 options factory loading saved cited research reports for one idea. */
export function ideaReportsQueryOptions(
  client: SoloMastApiClient,
  workspaceId: string,
  ideaId: string,
) {
  return queryOptions<IdeaResearchReport[]>({
    queryKey: ideasKeys.reports(workspaceId, ideaId),
    enabled: Boolean(workspaceId) && Boolean(ideaId),
    queryFn: async ({ signal }) => {
      const res = await listIdeaResearchReports({
        client,
        path: { workspaceId, ideaId },
        signal,
      });
      return res.items;
    },
  });
}

/** TanStack Query v5 options factory for enabled AI models selectable for background research. */
export function ideaResearchModelsQueryOptions(client: SoloMastApiClient, workspaceId: string) {
  return queryOptions<AiModel[]>({
    queryKey: ideasKeys.models(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listAiModels({ client, path: { workspaceId }, signal });
      return res.items.filter((m) => m.enabled);
    },
  });
}

/** TanStack Query v5 options factory loading workspace-scoped persisted idea categories. */
export function ideaCategoriesQueryOptions(client: SoloMastApiClient, workspaceId: string) {
  return queryOptions<IdeaCategory[]>({
    queryKey: ideasKeys.categories(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const res = await listIdeaCategories({ client, path: { workspaceId }, signal });
      return res.items;
    },
  });
}
