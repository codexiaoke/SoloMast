import { listBackgroundTasks, listIdeas, listProjects } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';

import { useApiClient } from './api-context';
import { mapApiProjectToRecord } from './project-adapter';
import { mapApiTaskToRecord } from './task-adapter';
import { readWorkbenchDataset, type WorkbenchDataset } from './workbench-store';

/** Workspace-scoped summary query key powering the global shell and command palette. */
export const workspaceSummaryKeys = {
  summary: (workspaceId: string) => [workspaceId, 'shell', 'summary'] as const,
};

export interface WorkspaceSummary {
  projects: WorkbenchDataset['projects'];
  devices: WorkbenchDataset['devices'];
  approvals: WorkbenchDataset['approvals'];
  tasks: WorkbenchDataset['tasks'];
  ideaCount: number;
  pendingApprovalCount: number;
  pausedTaskCount: number;
}

/** Reads real persisted projects/tasks/ideas for Shell navigation alongside M2/M3 preview fixtures. */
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
      const preview = readWorkbenchDataset();
      const projects = projectsRes.items.map((p) => mapApiProjectToRecord(p));
      const tasks = tasksRes.items.map(mapApiTaskToRecord);

      return {
        projects,
        devices: preview.devices,
        approvals: preview.approvals,
        tasks,
        ideaCount: ideasRes.total,
        pendingApprovalCount: preview.approvals.filter((a) => a.status === 'pending').length,
        pausedTaskCount: tasks.filter((t) => t.status === 'paused_error').length,
      };
    },
  });
}
