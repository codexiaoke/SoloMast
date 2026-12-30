import { listBackgroundTasks, listProjects, listTimelineEvents } from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import { mapApiProjectToRecord } from '../../../core/project-adapter';
import { mapApiTaskToRecord } from '../../../core/task-adapter';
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

function buildRecentCadence(
  events: ReadonlyArray<{ eventType: string; occurredAt: string }>,
): WorkbenchDataset['dailyActivity'] {
  const now = new Date();
  const buckets = new Map<string, WorkbenchDataset['dailyActivity'][number]>();
  for (let offset = 6; offset >= 0; offset--) {
    const d = new Date(now);
    d.setDate(now.getDate() - offset);
    const day = `${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
    buckets.set(day, { day, deploys: 0, agentReports: 0, approvals: 0 });
  }
  for (const ev of events) {
    const d = new Date(ev.occurredAt);
    if (Number.isNaN(d.getTime())) continue;
    const day = `${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
    const b = buckets.get(day);
    if (!b) continue;
    if (ev.eventType.startsWith('idea.') || ev.eventType.startsWith('research.')) {
      b.agentReports += 1;
    } else if (ev.eventType.startsWith('auth.') || ev.eventType.startsWith('approval.')) {
      b.approvals += 1;
    } else {
      b.deploys += 1;
    }
  }
  return Array.from(buckets.values());
}

/** Fetches real PostgreSQL projects, tasks, and timeline cadence plus M2/M3 preview widgets. */
export function useOverviewDashboard(workspaceId: string) {
  const client = useApiClient();
  return useQuery<OverviewDashboardData>({
    queryKey: overviewKeys.dashboard(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async ({ signal }) => {
      const [projectsRes, tasksRes, timelineRes] = await Promise.all([
        listProjects({ client, path: { workspaceId }, query: { limit: 50 }, signal }),
        listBackgroundTasks({ client, path: { workspaceId }, query: { limit: 50 }, signal }),
        listTimelineEvents({ client, path: { workspaceId }, query: { limit: 100 }, signal }),
      ]);
      const preview = readWorkbenchDataset();
      const projects = projectsRes.items.map((p) => mapApiProjectToRecord(p));
      const tasks = tasksRes.items.map(mapApiTaskToRecord);

      return {
        devices: preview.devices,
        latencySeries: preview.latencySeries,
        dailyActivity: buildRecentCadence(timelineRes.items),
        hostResources: preview.hostResources,
        projects,
        schedule: preview.schedule,
        pendingApprovals: preview.approvals.filter((a) => a.status === 'pending'),
        pausedTasks: tasks.filter((t) => t.status === 'paused_error'),
        activeTasks: tasks.filter((t) => t.status === 'running' || t.status === 'queued'),
      };
    },
  });
}

/** Toggles completion state of a preview personal schedule item. */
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

/** Reschedules a preview personal schedule item due date. */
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
