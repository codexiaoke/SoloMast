import { formatApiError } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useEffect, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { useBackgroundTasks, useCancelBackgroundTask } from '../../api/use-operations';

export type OperationsTab = 'approvals' | 'tasks';

/** Orchestrates real background tasks (with live updates and cancel) for Operations Center. */
export function useOperationsPage(initialTab: OperationsTab = 'tasks', initialSelectedId?: string) {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [tab, setTabState] = useState<OperationsTab>(initialTab);
  const [selectedTaskId, setSelectedTaskId] = useState<string>(
    initialTab === 'tasks' && initialSelectedId ? initialSelectedId : '',
  );
  const [mobileDetailOpen, setMobileDetailOpen] = useState(false);

  useEffect(() => {
    setTabState(initialTab);
    if (initialSelectedId && initialTab === 'tasks') {
      setSelectedTaskId(initialSelectedId);
    }
  }, [initialTab, initialSelectedId]);

  const setTab = (next: OperationsTab) => {
    setTabState(next);
    void navigate({ to: '/operations', search: { tab: next }, replace: true });
  };

  const tasksQuery = useBackgroundTasks(workspace.id);
  const cancelTask = useCancelBackgroundTask(workspace.id);

  const tasks = tasksQuery.data ?? [];
  const activeTask = tasks.find((item) => item.id === selectedTaskId) ?? tasks[0];

  const handleSelectTask = (taskId: string, openMobileDrawer = false) => {
    setSelectedTaskId(taskId);
    if (openMobileDrawer) setMobileDetailOpen(true);
  };

  const handleCancelTask = (taskId: string) => {
    cancelTask.mutate(taskId, {
      onSuccess: () => showToast('已发送取消请求，任务将自动停止'),
      onError: (err) => showToast(formatApiError(err, '取消后台任务失败')),
    });
  };

  return {
    tab,
    setTab,
    tasks,
    loadingTasks: tasksQuery.isLoading,
    cancelingTask: cancelTask.isPending,
    activeTask,
    mobileDetailOpen,
    setMobileDetailOpen,
    handleSelectTask,
    handleCancelTask,
  };
}
