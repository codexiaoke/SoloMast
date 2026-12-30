import {
  formatApiError,
  type WorkItem,
  type WorkItemPriority,
  type WorkItemStatus,
} from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useMemo, useState } from 'react';

import { useWorkspaceSummary } from '../../../../core/use-workspace-summary';
import {
  useCreateWorkItem,
  useDeleteWorkItem,
  useUpdateWorkItem,
  useWorkItems,
} from '../../../../core/work-items-api';
import { useWorkspace } from '../../../../core/workspace-context';
import { getTodayIsoDate } from '../../../../shared/components/ui/date-picker';
import { useToastStore } from '../../../../shared/hooks/use-toast';

export type MyWorkViewTab = 'today' | 'upcoming' | 'inbox' | 'done';

/** Orchestrates cross-project tasks, today's personal schedule, and quick inbox capture. */
export function useMyWorkPage() {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [tab, setTab] = useState<MyWorkViewTab>('today');
  const [quickTitle, setQuickTitle] = useState('');
  const [quickProjectId, setQuickProjectId] = useState('');
  const [quickPriority, setQuickPriority] = useState<WorkItemPriority>('medium');

  const itemsQuery = useWorkItems(workspace.id, { scope: 'my' });
  const summaryQuery = useWorkspaceSummary(workspace.id);
  const createItem = useCreateWorkItem(workspace.id);
  const updateItem = useUpdateWorkItem(workspace.id);
  const deleteItem = useDeleteWorkItem(workspace.id);

  const allItems = itemsQuery.data ?? [];
  const projects = summaryQuery.data?.projects ?? [];
  const projectMap = useMemo(
    () => new Map(projects.map((project) => [project.id, project.name])),
    [projects],
  );
  const todayIso = getTodayIsoDate();

  const counts = useMemo(() => {
    let today = 0;
    let upcoming = 0;
    let inbox = 0;
    let done = 0;
    for (const item of allItems) {
      if (item.status === 'done' || item.status === 'canceled') {
        done += 1;
        continue;
      }
      if (item.status === 'inbox') {
        inbox += 1;
        continue;
      }
      upcoming += 1;
      const targetDate = item.plannedDate || item.dueDate || '';
      if ((targetDate && targetDate <= todayIso) || item.status === 'doing') {
        today += 1;
      }
    }
    return { today, upcoming, inbox, done };
  }, [allItems, todayIso]);

  const visibleItems = useMemo(() => {
    return allItems.filter((item) => {
      if (tab === 'done') return item.status === 'done' || item.status === 'canceled';
      if (tab === 'inbox') return item.status === 'inbox';
      if (item.status === 'done' || item.status === 'canceled' || item.status === 'inbox') {
        return false;
      }
      if (tab === 'upcoming') return true;
      const targetDate = item.plannedDate || item.dueDate || '';
      return (Boolean(targetDate) && targetDate <= todayIso) || item.status === 'doing';
    });
  }, [allItems, tab, todayIso]);

  const handleQuickAdd = (event: React.FormEvent) => {
    event.preventDefault();
    const cleaned = quickTitle.trim();
    if (!cleaned || createItem.isPending) return;

    const isInbox = tab === 'inbox';
    createItem.mutate(
      {
        title: cleaned,
        projectId: isInbox ? null : quickProjectId || null,
        status: isInbox ? 'inbox' : 'todo',
        priority: quickPriority,
        plannedDate: tab === 'today' ? todayIso : null,
        personalOnly: isInbox || !quickProjectId,
      },
      {
        onSuccess: () => {
          setQuickTitle('');
          showToast(isInbox ? '已收入个人收集箱' : '已添加到日程');
        },
        onError: (err) => showToast(formatApiError(err, '创建任务失败')),
      },
    );
  };

  const handleToggleDone = (item: WorkItem) => {
    const nextStatus: WorkItemStatus = item.status === 'done' ? 'todo' : 'done';
    updateItem.mutate(
      { workItemId: item.id, body: { status: nextStatus } },
      { onError: (err) => showToast(formatApiError(err, '更新状态失败')) },
    );
  };

  const handleChangeStatus = (item: WorkItem, status: WorkItemStatus) => {
    updateItem.mutate(
      { workItemId: item.id, body: { status } },
      { onError: (err) => showToast(formatApiError(err, '更新状态失败')) },
    );
  };

  const handleChangePriority = (item: WorkItem, priority: WorkItemPriority) => {
    updateItem.mutate(
      { workItemId: item.id, body: { priority } },
      { onError: (err) => showToast(formatApiError(err, '更新优先级失败')) },
    );
  };

  const handlePlanDate = (item: WorkItem, plannedDate: string | null) => {
    updateItem.mutate(
      {
        workItemId: item.id,
        body: plannedDate
          ? { plannedDate, status: item.status === 'inbox' ? 'todo' : undefined }
          : { clearPlannedDate: true },
      },
      {
        onSuccess: () => showToast(plannedDate ? `已排入 ${plannedDate}` : '已清除计划日期'),
        onError: (err) => showToast(formatApiError(err, '调整计划日期失败')),
      },
    );
  };

  const handleDelete = (item: WorkItem) => {
    deleteItem.mutate(item.id, {
      onSuccess: () => showToast(`已删除「${item.title}」`),
      onError: (err) => showToast(formatApiError(err, '删除任务失败')),
    });
  };

  const openProject = (projectId: string) => {
    void navigate({
      to: '/projects/$projectId',
      params: { projectId },
      search: { tab: 'tasks' },
    });
  };

  return {
    tab,
    setTab,
    counts,
    visibleItems,
    loading: itemsQuery.isLoading,
    projects,
    projectMap,
    quickTitle,
    setQuickTitle,
    quickProjectId,
    setQuickProjectId,
    quickPriority,
    setQuickPriority,
    creating: createItem.isPending,
    handleQuickAdd,
    handleToggleDone,
    handleChangeStatus,
    handleChangePriority,
    handlePlanDate,
    handleDelete,
    openProject,
  };
}
