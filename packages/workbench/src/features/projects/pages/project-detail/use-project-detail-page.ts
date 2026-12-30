import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';

import type { ProjectEnvRecord } from '../../../../core/workbench-store';
import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useCycleProjectTask,
  useProjectDetail,
  useRescheduleProjectTask,
  useSaveHandoverNote,
  useSetAgentState,
  useSubmitReleasePreflight,
  useUpdateProjectEnv,
} from '../../api/use-project-detail';

export type ProjectDetailTab = 'handover' | 'tasks' | 'agents' | 'envs';

/** Orchestrates project detail tabs, handover edits, task updates, agent revocations, and preflight. */
export function useProjectDetailPage(projectId: string, initialTab: ProjectDetailTab = 'handover') {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [tab, setTab] = useState<ProjectDetailTab>(initialTab);
  const [preflightOpen, setPreflightOpen] = useState(false);

  const detail = useProjectDetail(workspace.id, projectId);
  const saveHandover = useSaveHandoverNote(workspace.id, projectId);
  const cycleTask = useCycleProjectTask(workspace.id, projectId);
  const rescheduleTask = useRescheduleProjectTask(workspace.id, projectId);
  const setAgentState = useSetAgentState(workspace.id, projectId);
  const updateEnv = useUpdateProjectEnv(workspace.id, projectId);
  const submitPreflight = useSubmitReleasePreflight(workspace.id, projectId);

  const handleSaveHandover = (note: string) => {
    saveHandover.mutate(note, {
      onSuccess: () => showToast('交接摘要已更新，所有已接入设备与 Agent 下次拉取可见'),
    });
  };

  const handleRevokeAgent = (agentId: string, agentName: string) => {
    setAgentState.mutate(
      { agentId, state: 'revoked' },
      {
        onSuccess: () => {
          showToast(`已立即吊销 ${agentName} 凭证`, {
            actionLabel: '撤销',
            onAction: () => {
              setAgentState.mutate({ agentId, state: 'active' });
            },
          });
        },
      },
    );
  };

  const handleRestoreAgent = (agentId: string, agentName: string) => {
    setAgentState.mutate(
      { agentId, state: 'active' },
      { onSuccess: () => showToast(`已恢复 ${agentName} 的临时授权（30 分钟）`) },
    );
  };

  const handleUpdateEnv = (
    envName: string,
    patch: { accessPolicy?: ProjectEnvRecord['accessPolicy']; paused?: boolean },
  ) => {
    updateEnv.mutate(
      { envName, ...patch },
      {
        onSuccess: () => {
          if (patch.paused !== undefined) {
            showToast(patch.paused ? `已暂停 ${envName} 公网入口` : `已恢复 ${envName} 公网访问`);
          } else if (patch.accessPolicy) {
            showToast(`已将 ${envName} 访问策略更新为 ${patch.accessPolicy}`);
          }
        },
      },
    );
  };

  const handleSubmitPreflight = () => {
    submitPreflight.mutate(undefined, {
      onSuccess: (approvalId) => {
        setPreflightOpen(false);
        showToast('发布预演已提交至审批台，需经人工确认后方可执行', {
          actionLabel: '去审批',
          onAction: () => {
            void navigate({
              to: '/operations',
              search: { tab: 'approvals', selectedId: approvalId },
            });
          },
        });
      },
    });
  };

  const openApproval = (approvalId: string) => {
    void navigate({ to: '/operations', search: { tab: 'approvals', selectedId: approvalId } });
  };

  return {
    project: detail.data?.project,
    hostResources: detail.data?.hostResources ?? [],
    tab,
    setTab,
    preflightOpen,
    setPreflightOpen,
    handleSaveHandover,
    handleCycleTask: (taskId: string) => cycleTask.mutate(taskId),
    handleRescheduleTask: (taskId: string, due: string) =>
      rescheduleTask.mutate(
        { taskId, due },
        { onSuccess: () => showToast(`已调整任务截止日期至 ${due}`) },
      ),
    handleRevokeAgent,
    handleRestoreAgent,
    handleUpdateEnv,
    handleSubmitPreflight,
    openApproval,
  };
}
