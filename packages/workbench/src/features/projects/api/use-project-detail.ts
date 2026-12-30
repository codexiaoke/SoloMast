import {
  type CreateProjectMemoryRequest,
  createProjectMemory,
  type Project,
  type ProjectStage,
  type UpdateProjectRequest,
  updateProject,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import { mapApiProjectToRecord } from '../../../core/project-adapter';
import type { ProjectRecord } from '../../../core/workbench-store';
import {
  projectDetailQueryOptions,
  projectMemoriesQueryOptions,
  projectSourcesQueryOptions,
  projectsListQueryOptions,
} from './projects.queries';
import { projectKeys } from './query-keys';

/** Lists persisted workspace projects mapped to workbench ProjectRecord cards. */
export function useProjectsList(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    ...projectsListQueryOptions(client, workspaceId),
    select: (items): ProjectRecord[] => items.map((p) => mapApiProjectToRecord(p)),
  });
}

/** Reads a single persisted project record from PostgreSQL. */
export function useProjectDetail(workspaceId: string, projectId: string) {
  const client = useApiClient();
  return useQuery<Project>(projectDetailQueryOptions(client, workspaceId, projectId));
}

/** Reads persisted project memories (idea_origin, research_report, handoff, decision, note). */
export function useProjectMemories(workspaceId: string, projectId: string) {
  const client = useApiClient();
  return useQuery(projectMemoriesQueryOptions(client, workspaceId, projectId));
}

/** Reads persisted repositories, local directories, and service bindings attached to a project. */
export function useProjectSources(workspaceId: string, projectId: string) {
  const client = useApiClient();
  return useQuery(projectSourcesQueryOptions(client, workspaceId, projectId));
}

/** Updates a persisted project's name, summary, stage, or repository URL. */
export function useUpdateProject(workspaceId: string, projectId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: UpdateProjectRequest) =>
      updateProject({
        client,
        path: { workspaceId, projectId },
        body,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: projectKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'shell'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'overview'] });
    },
  });
}

/** Appends a persisted manual handover note, architectural decision, or note to project_memories. */
export function useCreateProjectMemory(workspaceId: string, projectId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateProjectMemoryRequest) =>
      createProjectMemory({
        client,
        path: { workspaceId, projectId },
        body,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: projectKeys.memories(workspaceId, projectId),
      });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
    },
  });
}

/** Updates a persisted project's lifecycle stage via PATCH /api/v1/workspaces/{ws}/projects/{id}. */
export function useUpdateProjectStage(workspaceId: string, projectId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (stage: ProjectStage) =>
      updateProject({
        client,
        path: { workspaceId, projectId },
        body: { stage },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: projectKeys.all(workspaceId) });
      // Cross-module invalidation updates Sidebar badges, Overview matrix, and Operation Timeline.
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'shell'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'overview'] });
    },
  });
}
