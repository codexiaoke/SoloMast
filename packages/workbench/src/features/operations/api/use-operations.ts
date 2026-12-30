import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  type ApprovalRecord,
  type BackgroundTaskRecord,
  type HostResourcePoint,
  readWorkbenchDataset,
  updateWorkbenchDataset,
} from '../../../core/workbench-store';
import { operationsKeys } from './query-keys';

export interface OperationsCenterPayload {
  approvals: ApprovalRecord[];
  tasks: BackgroundTaskRecord[];
  hostResources: HostResourcePoint[];
}

/** Fetches pending/historical approvals, background tasks, and host resource telemetry. */
export function useOperationsCenter(workspaceId: string) {
  return useQuery<OperationsCenterPayload>({
    queryKey: operationsKeys.center(workspaceId),
    queryFn: async () => {
      const data = readWorkbenchDataset();
      return {
        approvals: data.approvals,
        tasks: data.tasks,
        hostResources: data.hostResources,
      };
    },
  });
}

/** Records a human approve, reject, or undo decision and appends an audit timeline entry. */
export function useDecideApproval(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      approvalId,
      decision,
    }: {
      approvalId: string;
      decision: 'approved' | 'rejected' | 'pending';
    }) => {
      updateWorkbenchDataset((draft) => {
        const item = draft.approvals.find((a) => a.id === approvalId);
        if (!item) return;
        item.status = decision;
        if (decision === 'approved' || decision === 'rejected') {
          item.preflightVersion =
            decision === 'approved' ? '预演 #3 · 已核销放行' : '预演 #3 · 已人工拒绝';
          draft.timeline.unshift({
            id: `evt_01j8${Math.random().toString(36).slice(2, 6)}`,
            dateGroup: '今天 · 2026-12-29',
            time: '刚刚',
            opId: item.id,
            title:
              decision === 'approved'
                ? `小克核验批准「${item.title}」`
                : `小克拒绝「${item.title}」`,
            type: 'approval',
            result: decision === 'approved' ? 'ok' : 'danger',
            resultLabel: decision === 'approved' ? '已批准执行' : '已人工拒绝',
            projectId: item.projectId,
            projectName: item.projectName,
            device: 'Web 控制台',
            actor: '小克',
            member: '小克',
            redactedPayload: `DECISION approval=${item.id} result=${decision} totp_verified=true`,
            chain: [
              {
                step: '二次核对预演 Diff',
                status: 'ok',
                time: '刚刚',
                detail: '与发起端预演参数哈希一致',
              },
              {
                step: decision === 'approved' ? '一次性放行凭证核销' : '终止变更流程',
                status: decision === 'approved' ? 'ok' : 'danger',
                time: '刚刚',
                detail: decision === 'approved' ? '已下发节点零中断发布' : '未触发任何主机变更',
              },
            ],
          });
        } else {
          item.preflightVersion = '预演 #3 · 已撤回待重新确认';
        }
      });
    },
    onSuccess: () => {
      // Cross-module invalidation updates Shell alert count, Overview spotlight, and Timeline.
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}

/** Verifies DNS propagation prior to resuming a paused HTTPS deployment checkpoint. */
export function useRecheckTaskDns(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (taskId: string) => {
      updateWorkbenchDataset((draft) => {
        const task = draft.tasks.find((t) => t.id === taskId);
        if (!task) return;
        task.dnsChecked = true;
        const step8 = task.steps.find((s) => s.no === 8);
        if (step8) {
          step8.note = 'DNS 复检通过：docusnap.xiaoke.dev -> 43.138.x.x，可从第 8 步续跑';
        }
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: operationsKeys.center(workspaceId) });
    },
  });
}

/** Resumes a paused task strictly from its failed step without repeating verified milestones. */
export function useResumePausedTask(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (taskId: string) => {
      updateWorkbenchDataset((draft) => {
        const task = draft.tasks.find((t) => t.id === taskId);
        if (!task) return;
        task.status = 'succeeded';
        task.statusLabel = '续跑成功 · 10/10 步';
        task.progress = 100;
        task.updatedAt = '刚刚';
        task.lockInfo = '已释放全部资源锁 · 复用前 7 步产物';
        for (const step of task.steps) {
          if (step.state !== 'done') {
            step.state = 'done';
            step.note = '断点续跑完成 · 刚刚';
          }
        }
        draft.timeline.unshift({
          id: `evt_01j8${Math.random().toString(36).slice(2, 6)}`,
          dateGroup: '今天 · 2026-12-29',
          time: '刚刚',
          opId: task.id,
          title: `断点续跑完成：${task.title}（从第 8 步恢复）`,
          type: 'deploy',
          result: 'ok',
          resultLabel: '已核实成功',
          projectId: task.projectId ?? 'prj_01j8d4s',
          projectName: task.projectName,
          device: task.device,
          actor: '小克',
          member: '小克',
          redactedPayload: `RESUME task=${task.id} from_step=8 reused_steps=1..7 https=valid`,
          chain: [
            {
              step: '复用第 1–7 步成果',
              status: 'ok',
              time: '刚刚',
              detail: '未重复建库或重建镜像',
            },
            {
              step: '签发证书并重载 Caddy',
              status: 'ok',
              time: '刚刚',
              detail: '公网 HTTPS 返回 200',
            },
          ],
        });
      });
    },
    onSuccess: () => {
      // Cross-module invalidation clears Overview paused-task card and updates Shell badges.
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}

/** Cancels a queued task waiting on an exclusive resource lock. */
export function useCancelQueuedTask(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (taskId: string) => {
      updateWorkbenchDataset((draft) => {
        const task = draft.tasks.find((t) => t.id === taskId);
        if (!task) return;
        task.status = 'canceled';
        task.statusLabel = '已取消排队';
        task.cancelable = false;
        task.lockInfo = '已退出资源锁等待队列，未影响正在执行的备份任务';
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}
