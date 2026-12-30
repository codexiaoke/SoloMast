import { formatApiError } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useEffect, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useBackgroundTasks,
  useCancelBackgroundTask,
  useDecideApproval,
  useOperationsPreview,
} from '../../api/use-operations';

export type OperationsTab = 'approvals' | 'tasks';

/** Orchestrates real River background tasks (with SSE sync and cancel) and preview approvals. */
export function useOperationsPage(
  initialTab: OperationsTab = 'approvals',
  initialSelectedId?: string,
) {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [tab, setTabState] = useState<OperationsTab>(initialTab);
  const [selectedApprovalId, setSelectedApprovalId] = useState<string>(
    initialTab === 'approvals' && initialSelectedId ? initialSelectedId : '',
  );
  const [selectedTaskId, setSelectedTaskId] = useState<string>(
    initialTab === 'tasks' && initialSelectedId ? initialSelectedId : '',
  );
  const [mobileDetailOpen, setMobileDetailOpen] = useState(false);
  const [totpCode, setTotpCode] = useState('');
  const [totpError, setTotpError] = useState('');

  useEffect(() => {
    setTabState(initialTab);
    if (initialSelectedId) {
      if (initialTab === 'approvals') setSelectedApprovalId(initialSelectedId);
      if (initialTab === 'tasks') setSelectedTaskId(initialSelectedId);
    }
  }, [initialTab, initialSelectedId]);

  const setTab = (next: OperationsTab) => {
    setTabState(next);
    void navigate({ to: '/operations', search: { tab: next }, replace: true });
  };

  const preview = useOperationsPreview(workspace.id);
  const tasksQuery = useBackgroundTasks(workspace.id);
  const decideApproval = useDecideApproval(workspace.id);
  const cancelTask = useCancelBackgroundTask(workspace.id);

  const approvals = preview.data?.approvals ?? [];
  const tasks = tasksQuery.data ?? [];
  const hostResources = preview.data?.hostResources ?? [];

  const activeApproval = approvals.find((item) => item.id === selectedApprovalId) ?? approvals[0];
  const activeTask = tasks.find((item) => item.id === selectedTaskId) ?? tasks[0];

  const handleSelectApproval = (approvalId: string, openMobileDrawer = false) => {
    setSelectedApprovalId(approvalId);
    setTotpCode('');
    setTotpError('');
    if (openMobileDrawer) setMobileDetailOpen(true);
  };

  const handleSelectTask = (taskId: string, openMobileDrawer = false) => {
    setSelectedTaskId(taskId);
    if (openMobileDrawer) setMobileDetailOpen(true);
  };

  const handleApprove = (approvalId: string, requiresTotp: boolean) => {
    if (requiresTotp && totpCode.trim().length !== 6) {
      setTotpError('预览审批演示：请输入 6 位数字或点击下方演示按钮');
      return;
    }
    setTotpError('');
    decideApproval.mutate(
      { approvalId, decision: 'approved' },
      {
        onSuccess: () => {
          setTotpCode('');
          setMobileDetailOpen(false);
          showToast('预览审批已标记批准（真实发布审批将在 M3 B11 接入）');
        },
      },
    );
  };

  const handleReject = (approvalId: string) => {
    setTotpError('');
    decideApproval.mutate(
      { approvalId, decision: 'rejected' },
      {
        onSuccess: () => {
          setMobileDetailOpen(false);
          showToast('预览审批已标记拒绝');
        },
      },
    );
  };

  const handleCancelTask = (taskId: string) => {
    cancelTask.mutate(taskId, {
      onSuccess: () => showToast('已向 River 队列发出取消指令，任务状态将自动收敛'),
      onError: (err) => showToast(formatApiError(err, '取消后台任务失败')),
    });
  };

  return {
    tab,
    setTab,
    approvals,
    tasks,
    loadingTasks: tasksQuery.isLoading,
    cancelingTask: cancelTask.isPending,
    hostResources,
    activeApproval,
    activeTask,
    mobileDetailOpen,
    setMobileDetailOpen,
    totpCode,
    setTotpCode: (next: string) => {
      setTotpCode(next);
      if (totpError) setTotpError('');
    },
    totpError,
    handleSelectApproval,
    handleSelectTask,
    handleApprove,
    handleReject,
    handleRecheckDns: () => showToast('断点续跑与 DNS 复检将在 M3（B10–B11）接入'),
    handleResumeTask: () => showToast('断点续跑将在 M3（B11）接入'),
    handleCancelTask,
  };
}
