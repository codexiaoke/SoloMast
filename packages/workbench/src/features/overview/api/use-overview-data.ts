import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  readWorkbenchDataset,
  updateWorkbenchDataset,
  type WorkbenchDataset,
} from '../../../core/workbench-store';
import { overviewKeys } from './query-keys';

export interface OverviewDashboardData {
  devices: WorkbenchDataset['devices'];
  latencySeries: WorkbenchDataset['latencySeries'];
  dailyActivity: WorkbenchDataset['dailyActivity'];
  hostResources: WorkbenchDataset['hostResources'];
  projects: WorkbenchDataset['projects'];
  schedule: WorkbenchDataset['schedule'];
  pendingApprovals: WorkbenchDataset['approvals'];
  pausedTasks: WorkbenchDataset['tasks'];
  activeTasks: WorkbenchDataset['tasks'];
}

/** Fetches aggregated cross-project overview metrics, charts, and schedules for the workspace. */
export function useOverviewDashboard(workspaceId: string) {
  return useQuery<OverviewDashboardData>({
    queryKey: overviewKeys.dashboard(workspaceId),
    queryFn: async () => {
      const data = readWorkbenchDataset();
      return {
        devices: data.devices,
        latencySeries: data.latencySeries,
        dailyActivity: data.dailyActivity,
        hostResources: data.hostResources,
        projects: data.projects,
        schedule: data.schedule,
        pendingApprovals: data.approvals.filter((a) => a.status === 'pending'),
        pausedTasks: data.tasks.filter((t) => t.status === 'paused_error'),
        activeTasks: data.tasks.filter((t) => t.status === 'running' || t.status === 'queued'),
      };
    },
  });
}

/** Toggles completion state of a personal schedule item inside the active workspace. */
export function useToggleScheduleItem(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (itemId: string) => {
      updateWorkbenchDataset((draft) => {
        const target = draft.schedule.find((s) => s.id === itemId);
        if (target) target.done = !target.done;
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: overviewKeys.dashboard(workspaceId) });
    },
  });
}

/** Reschedules a personal schedule item due date through the anchored date picker. */
export function useRescheduleItem(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ itemId, due }: { itemId: string; due: string }) => {
      updateWorkbenchDataset((draft) => {
        const target = draft.schedule.find((s) => s.id === itemId);
        if (target) target.due = due;
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: overviewKeys.dashboard(workspaceId) });
    },
  });
}
