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
          showToast('已标记批准（当前为示例预览）');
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
      onSuccess: () => showToast('已发送取消请求，任务将自动停止'),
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
    handleRecheckDns: () => showToast('DNS 复检与断点续跑功能建设中'),
    handleResumeTask: () => showToast('断点续跑功能建设中'),
    handleCancelTask,
  };
}
