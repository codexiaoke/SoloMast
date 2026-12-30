import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { usePanelHealth } from '../../api/use-health';
import { useOverviewDashboard } from '../../api/use-overview-data';

export type ProjectStageFilter = 'all' | 'active' | 'live';

/** Orchestrates strictly real cross-project overview queries and navigation actions. */
export function useHomePage() {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const [stageFilter, setStageFilter] = useState<ProjectStageFilter>('all');

  const dashboard = useOverviewDashboard(workspace.id);
  const health = usePanelHealth(workspace.id);

  const projects = dashboard.data?.projects ?? [];
  const filteredProjects =
    stageFilter === 'all' ? projects : projects.filter((p) => p.stageGroup === stageFilter);

  const openTask = (taskId?: string) => {
    void navigate({ to: '/operations', search: { tab: 'tasks', selectedId: taskId } });
  };

  const openProject = (projectId: string) => {
    void navigate({
      to: '/projects/$projectId',
      params: { projectId },
      search: { tab: 'handover' },
    });
  };

  const openTimelineDay = (day: string | null) => {
    if (!day) return;
    void navigate({ to: '/timeline', search: { day } });
  };

  return {
    workspace,
    dashboard,
    health,
    stageFilter,
    setStageFilter,
    filteredProjects,
    openTask,
    openProject,
    openTimelineDay,
    openIdeas: () => void navigate({ to: '/ideas', search: {} }),
    openNewProject: () => void navigate({ to: '/projects/import' }),
    openModels: () => void navigate({ to: '/agents', search: { tab: 'models' } }),
  };
}
