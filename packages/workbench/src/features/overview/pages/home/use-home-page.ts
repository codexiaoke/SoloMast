import { formatApiError, type WorkItem } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useMemo, useState } from 'react';

import { useUpdateWorkItem, useWorkItems } from '../../../../core/work-items-api';
import { useWorkspace } from '../../../../core/workspace-context';
import { getTodayIsoDate } from '../../../../shared/components/ui/date-picker';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { usePanelHealth } from '../../api/use-health';
import { useOverviewDashboard } from '../../api/use-overview-data';

export type ProjectStageFilter = 'all' | 'active' | 'live';

/** Orchestrates strictly real cross-project overview queries, today's tasks, and navigation actions. */
export function useHomePage() {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);
  const [stageFilter, setStageFilter] = useState<ProjectStageFilter>('all');

  const dashboard = useOverviewDashboard(workspace.id);
  const health = usePanelHealth(workspace.id);
  const workItemsQuery = useWorkItems(workspace.id, { scope: 'my' });
  const updateWorkItem = useUpdateWorkItem(workspace.id);

  const projects = dashboard.data?.projects ?? [];
  const projectNameMap = useMemo(() => new Map(projects.map((p) => [p.id, p.name])), [projects]);
  const filteredProjects =
    stageFilter === 'all' ? projects : projects.filter((p) => p.stageGroup === stageFilter);

  const todayIso = getTodayIsoDate();
  const todayItems = useMemo(() => {
    const items = workItemsQuery.data ?? [];
    return items
      .filter((item) => {
        if (item.status === 'done' || item.status === 'canceled' || item.status === 'inbox') {
          return false;
        }
        const target = item.plannedDate || item.dueDate || '';
        return (
          (Boolean(target) && target <= todayIso) ||
          item.status === 'doing' ||
          item.priority === 'urgent'
        );
      })
      .slice(0, 5);
  }, [todayIso, workItemsQuery.data]);

  const handleToggleTodayItem = (item: WorkItem) => {
    updateWorkItem.mutate(
      { workItemId: item.id, body: { status: item.status === 'done' ? 'todo' : 'done' } },
      {
        onSuccess: () => showToast(`已完成「${item.title}」`),
        onError: (err) => showToast(formatApiError(err, '更新任务失败')),
      },
    );
  };

  const openTask = (taskId?: string) => {
    void navigate({ to: '/operations', search: { tab: 'tasks', selectedId: taskId } });
  };

  const openProject = (projectId: string) => {
    void navigate({
      to: '/projects/$projectId',
      params: { projectId },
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
    projectNameMap,
    todayItems,
    handleToggleTodayItem,
    openItem: (projectId: string, item: string) =>
      void navigate({
        to: '/projects/$projectId/work-items',
        params: { projectId },
        search: { item },
      }),
    openTask,
    openProject,
    openTimelineDay,
    openMyWork: () => void navigate({ to: '/my-work' }),
    openIdeas: () => void navigate({ to: '/ideas', search: {} }),
    openNewProject: () => void navigate({ to: '/projects/import' }),
  };
}
