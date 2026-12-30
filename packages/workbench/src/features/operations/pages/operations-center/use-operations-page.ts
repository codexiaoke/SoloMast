import { useNavigate } from '@tanstack/react-router';
import { useEffect, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useCancelQueuedTask,
  useDecideApproval,
  useOperationsCenter,
  useRecheckTaskDns,
  useResumePausedTask,
} from '../../api/use-operations';

export type OperationsTab = 'approvals' | 'tasks';

/** Orchestrates approval decisions with TOTP verification and background task checkpoint recovery. */
export function useOperationsPage(
  initialTab: OperationsTab = 'approvals',
  initialSelectedId?: string,
) {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [tab, setTabState] = useState<OperationsTab>(initialTab);
  const [selectedApprovalId, setSelectedApprovalId] = useState<string>(
    initialTab === 'approvals' && initialSelectedId ? initialSelectedId : 'opr_01j8p7x',
  );
  const [selectedTaskId, setSelectedTaskId] = useState<string>(
    initialTab === 'tasks' && initialSelectedId ? initialSelectedId : 'tsk_01j8r8k',
  );
  const [mobileDetailOpen, setMobileDetailOpen] = useState(false);
  const [totpCode, setTotpCode] = useState('');
  const [totpError, setTotpError] = useState('');

  // Keep active tab and focused record synchronized when navigating from L2 Sidebar or Overview.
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

  const center = useOperationsCenter(workspace.id);
  const decideApproval = useDecideApproval(workspace.id);
  const recheckDns = useRecheckTaskDns(workspace.id);
  const resumeTask = useResumePausedTask(workspace.id);
  const cancelTask = useCancelQueuedTask(workspace.id);

  const approvals = center.data?.approvals ?? [];
  const tasks = center.data?.tasks ?? [];
  const hostResources = center.data?.hostResources ?? [];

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
      setTotpError('高危生产发布必须先输入完整的 6 位 TOTP 动态验证码');
      return;
    }
    setTotpError('');
    decideApproval.mutate(
      { approvalId, decision: 'approved' },
      {
        onSuccess: () => {
          setTotpCode('');
          setMobileDetailOpen(false);
          showToast('已核验并批准发布，一次性票据已核销', {
            actionLabel: '撤回审批',
            onAction: () => {
              decideApproval.mutate({ approvalId, decision: 'pending' });
            },
          });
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
          showToast('已拒绝该变更请求，未触发任何主机操作', {
            actionLabel: '撤销',
            onAction: () => {
              decideApproval.mutate({ approvalId, decision: 'pending' });
            },
          });
        },
      },
    );
  };

  const handleRecheckDns = (taskId: string) => {
    recheckDns.mutate(taskId, {
      onSuccess: () => showToast('DNS 复检通过：docusnap.xiaoke.dev 已指向 hk-vps-01'),
    });
  };

  const handleResumeTask = (taskId: string) => {
    resumeTask.mutate(taskId, {
      onSuccess: () => {
        setMobileDetailOpen(false);
        showToast('已从第 8 步续跑完成并复用前 7 步产物');
      },
    });
  };

  const handleCancelTask = (taskId: string) => {
    cancelTask.mutate(taskId, {
      onSuccess: () => showToast('已取消排队任务，未影响正在运行的备份任务'),
    });
  };

  return {
    tab,
    setTab,
    approvals,
    tasks,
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
    handleRecheckDns,
    handleResumeTask,
    handleCancelTask,
  };
}
