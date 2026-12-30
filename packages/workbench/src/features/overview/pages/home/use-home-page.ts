import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { usePanelHealth } from '../../api/use-health';
import {
  useOverviewDashboard,
  useRescheduleItem,
  useToggleScheduleItem,
} from '../../api/use-overview-data';

export type TelemetryChartTab = 'latency' | 'activity' | 'resources';
export type ProjectStageFilter = 'all' | 'active' | 'live';

/** Orchestrates cross-project overview queries, chart tabs, filters, and navigation actions. */
export function useHomePage() {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [chartTab, setChartTab] = useState<TelemetryChartTab>('latency');
  const [stageFilter, setStageFilter] = useState<ProjectStageFilter>('all');

  const dashboard = useOverviewDashboard(workspace.id);
  const health = usePanelHealth(workspace.id);
  const toggleSchedule = useToggleScheduleItem(workspace.id);
  const reschedule = useRescheduleItem(workspace.id);

  const projects = dashboard.data?.projects ?? [];
  const filteredProjects =
    stageFilter === 'all' ? projects : projects.filter((p) => p.stageGroup === stageFilter);

  const openApproval = (approvalId: string) => {
    void navigate({ to: '/operations', search: { tab: 'approvals', selectedId: approvalId } });
  };

  const openTaskRecovery = (taskId: string) => {
    void navigate({ to: '/operations', search: { tab: 'tasks', selectedId: taskId } });
  };

  const openProject = (projectId: string) => {
    void navigate({
      to: '/projects/$projectId',
      params: { projectId },
      search: { tab: 'handover' },
    });
  };

  const openTimelineEvent = (eventId: string) => {
    void navigate({ to: '/timeline', search: { focusEventId: eventId } });
  };

  const openTimelineDay = (day: string | null) => {
    if (!day) return;
    void navigate({ to: '/timeline', search: { day } });
  };

  const handleToggleSchedule = (itemId: string) => {
    toggleSchedule.mutate(itemId);
  };

  const handleReschedule = (itemId: string, due: string) => {
    reschedule.mutate({ itemId, due }, { onSuccess: () => showToast(`已将截止日期调整为 ${due}`) });
  };

  return {
    workspace,
    dashboard,
    health,
    chartTab,
    setChartTab,
    stageFilter,
    setStageFilter,
    filteredProjects,
    openApproval,
    openTaskRecovery,
    openProject,
    openTimelineEvent,
    openTimelineDay,
    handleToggleSchedule,
    handleReschedule,
  };
}
