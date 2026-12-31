import { listBackgroundTasks, listIdeas, listProjects } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';

import { useApiClient } from './api-context';
import { mapApiProjectToRecord } from './project-adapter';
import { mapApiTaskToRecord } from './task-adapter';
import type { WorkbenchDataset } from './workbench-store';

/** Workspace-scoped summary query key powering the global shell and command palette. */
export const workspaceSummaryKeys = {
  summary: (workspaceId: string) => [workspaceId, 'shell', 'summary'] as const,
};

export interface WorkspaceSummary {
  projects: WorkbenchDataset['projects'];
  tasks: WorkbenchDataset['tasks'];
  ideaCount: number;
  pausedTaskCount: number;
}

/** Reads strictly real workspace projects, tasks, and idea counts for Shell navigation. */
export function useWorkspaceSummary(workspaceId: string) {
  const client = useApiClient();
  return useQuery<WorkspaceSummary>({
    queryKey: workspaceSummaryKeys.summary(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const [projectsRes, tasksRes, ideasRes] = await Promise.all([
        listProjects({ client, path: { workspaceId }, query: { limit: 50 }, signal }),
        listBackgroundTasks({ client, path: { workspaceId }, query: { limit: 50 }, signal }),
        listIdeas({ client, path: { workspaceId }, query: { limit: 1 }, signal }),
      ]);
      const projects = projectsRes.items.map((p) => mapApiProjectToRecord(p));
      const tasks = tasksRes.items.map(mapApiTaskToRecord);

      return {
        projects,
        tasks,
        ideaCount: ideasRes.total,
        pausedTaskCount: tasks.filter((t) => t.status === 'paused_error').length,
      };
    },
  });
}
