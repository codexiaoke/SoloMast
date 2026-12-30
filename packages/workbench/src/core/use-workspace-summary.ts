import { useQuery } from '@tanstack/react-query';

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
  ideas: WorkbenchDataset['ideas'];
  pendingApprovalCount: number;
  pausedTaskCount: number;
}

/** Reads lightweight shell navigation metadata scoped by active workspaceId. */
export function useWorkspaceSummary(workspaceId: string) {
  return useQuery<WorkspaceSummary>({
    queryKey: workspaceSummaryKeys.summary(workspaceId),
    queryFn: async () => {
      const data = readWorkbenchDataset();
      return {
        projects: data.projects,
        devices: data.devices,
        approvals: data.approvals,
        tasks: data.tasks,
        ideas: data.ideas,
        pendingApprovalCount: data.approvals.filter((a) => a.status === 'pending').length,
        pausedTaskCount: data.tasks.filter((t) => t.status === 'paused_error').length,
      };
    },
  });
}
