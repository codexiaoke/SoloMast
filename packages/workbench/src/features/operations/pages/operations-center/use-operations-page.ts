import { formatApiError } from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { useBackgroundTasks, useCancelBackgroundTask } from '../../api/use-operations';

/** Orchestrates real background tasks (with live updates and cancel) for Operations Center. */
export function useOperationsPage(initialSelectedId?: string) {
  const { workspace } = useWorkspace();
  const showToast = useToastStore((s) => s.show);

  const [selectedTaskId, setSelectedTaskId] = useState<string>(initialSelectedId ?? '');
  const [mobileDetailOpen, setMobileDetailOpen] = useState(false);

  useEffect(() => {
    if (initialSelectedId) {
      setSelectedTaskId(initialSelectedId);
    }
  }, [initialSelectedId]);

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
