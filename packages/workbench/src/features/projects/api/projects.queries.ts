import {
  getProject,
  listProjectMemories,
  listProjectSources,
  listProjects,
  type Project,
  type ProjectMemory,
  type ProjectSource,
  type SoloMastApiClient,
} from '@solomast/api-client';
import { queryOptions } from '@tanstack/react-query';

import { projectKeys } from './query-keys';

/** TanStack Query v5 options factory for persisted workspace projects. */
export function projectsListQueryOptions(client: SoloMastApiClient, workspaceId: string) {
  return queryOptions<Project[]>({
    queryKey: projectKeys.list(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      // A credential can reference any project, including those beyond the first page.
      const items: Project[] = [];
      for (;;) {
        const page = await listProjects({
          client,
          path: { workspaceId },
          query: { limit: 100, offset: items.length },
          signal,
        });
        items.push(...page.items);
        if (!page.items.length || items.length >= page.total) return items;
      }
    },
  });
}

/** TanStack Query v5 options factory for one persisted project record. */
export function projectDetailQueryOptions(
  client: SoloMastApiClient,
  workspaceId: string,
  projectId: string,
) {
  return queryOptions<Project>({
    queryKey: projectKeys.detail(workspaceId, projectId),
    enabled: Boolean(workspaceId) && Boolean(projectId),
    queryFn: ({ signal }) =>
      getProject({
        client,
        path: { workspaceId, projectId },
        signal,
      }),
  });
}

/** TanStack Query v5 options factory for project memory entries (origin, research, handoffs, ADRs). */
export function projectMemoriesQueryOptions(
  client: SoloMastApiClient,
  workspaceId: string,
  projectId: string,
) {
  return queryOptions<ProjectMemory[]>({
    queryKey: projectKeys.memories(workspaceId, projectId),
    // An Agent can hand off outside this client without emitting a task event.
    staleTime: 0,
    refetchOnWindowFocus: true,
    enabled: Boolean(workspaceId) && Boolean(projectId),
    queryFn: async ({ signal }) => {
      const res = await listProjectMemories({
        client,
        path: { workspaceId, projectId },
        signal,
      });
      return res.items;
    },
  });
}

/** TanStack Query v5 options factory for Git repos, local directories, and service sources bound to a project. */
export function projectSourcesQueryOptions(
  client: SoloMastApiClient,
  workspaceId: string,
  projectId: string,
) {
  return queryOptions<ProjectSource[]>({
    queryKey: projectKeys.sources(workspaceId, projectId),
    enabled: Boolean(workspaceId) && Boolean(projectId),
    queryFn: async ({ signal }) => {
      const res = await listProjectSources({
        client,
        path: { workspaceId, projectId },
        signal,
      });
      return res.items;
    },
  });
}
