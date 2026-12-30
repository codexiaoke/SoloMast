import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  type HostResourcePoint,
  type ProjectEnvRecord,
  type ProjectRecord,
  type ProjectTaskItem,
  readWorkbenchDataset,
  updateWorkbenchDataset,
} from '../../../core/workbench-store';
import { projectKeys } from './query-keys';

export interface ProjectDetailPayload {
  project: ProjectRecord | undefined;
  hostResources: HostResourcePoint[];
}

const TASK_CYCLE: readonly ProjectTaskItem['status'][] = ['todo', 'doing', 'review', 'done'];

/** Reads a single workspace project along with host 2C2G resource telemetry. */
export function useProjectDetail(workspaceId: string, projectId: string) {
  return useQuery<ProjectDetailPayload>({
    queryKey: projectKeys.detail(workspaceId, projectId),
    queryFn: async () => {
      const data = readWorkbenchDataset();
      const project = data.projects.find((p) => p.id === projectId) ?? data.projects[0];
      return { project, hostResources: data.hostResources };
    },
  });
}

/** Updates the latest handover note so any device or Agent picks up the newest context. */
export function useSaveHandoverNote(workspaceId: string, projectId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (note: string) => {
      updateWorkbenchDataset((draft) => {
        const project = draft.projects.find((p) => p.id === projectId);
        if (!project) return;
        project.handover.next = note;
        project.handover.nextRefId = undefined;
        project.handover.nextTail = undefined;
        project.handover.updatedBy = '小克 · Web 控制台';
        project.handover.updatedAt = '刚刚';
        project.updatedAt = '刚刚';
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}

/** Cycles a project task through todo -> doing -> review -> done and recalculates progress. */
export function useCycleProjectTask(workspaceId: string, projectId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (taskId: string) => {
      updateWorkbenchDataset((draft) => {
        const project = draft.projects.find((p) => p.id === projectId);
        if (!project) return;
        const task = project.tasks.find((t) => t.id === taskId);
        if (!task) return;
        const currentIdx = TASK_CYCLE.indexOf(task.status);
        task.status = TASK_CYCLE[(currentIdx + 1) % TASK_CYCLE.length] ?? 'todo';
        const doneInList = project.tasks.filter((t) => t.status === 'done').length;
        project.progress = Math.min(
          100,
          Math.round((doneInList / Math.max(1, project.tasks.length)) * 100),
        );
      });
    },
    onSuccess: () => {
      // Cross-module invalidation keeps Overview project progress rings aligned.
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}

/** Reschedules a task due date within the selected project. */
export function useRescheduleProjectTask(workspaceId: string, projectId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ taskId, due }: { taskId: string; due: string }) => {
      updateWorkbenchDataset((draft) => {
        const project = draft.projects.find((p) => p.id === projectId);
        const task = project?.tasks.find((t) => t.id === taskId);
        if (task) task.due = due;
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: projectKeys.detail(workspaceId, projectId) });
    },
  });
}

/** Emergency-revokes or restores an external Agent credential with audit timeline logging. */
export function useSetAgentState(workspaceId: string, projectId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ agentId, state }: { agentId: string; state: 'active' | 'revoked' }) => {
      updateWorkbenchDataset((draft) => {
        const project = draft.projects.find((p) => p.id === projectId);
        const agent = project?.agents.find((a) => a.id === agentId);
        if (!project || !agent) return;
        agent.state = state;
        if (state === 'revoked') {
          agent.expiry = '已紧急撤权 · 凭证失效';
          draft.timeline.unshift({
            id: `evt_01j8${Math.random().toString(36).slice(2, 6)}`,
            dateGroup: '今天 · 2026-12-29',
            time: '刚刚',
            opId: `opr_01j8${Math.random().toString(36).slice(2, 6)}`,
            title: `紧急吊销 ${agent.name}（${agent.device}）在 ${project.name} 的访问凭证`,
            type: 'security',
            result: 'ok',
            resultLabel: '已撤权',
            projectId: project.id,
            projectName: project.name,
            device: agent.device,
            actor: '小克',
            member: '小克',
            redactedPayload: `REVOKE agent=${agent.id} project=${project.id} immediate=true`,
            chain: [
              {
                step: '吊销独立凭证',
                status: 'ok',
                time: '刚刚',
                detail: '1 秒内生效，其余 Agent 不受影响',
              },
            ],
          });
        } else {
          agent.expiry = '临时授权 · 已恢复 30 分钟';
        }
      });
    },
    onSuccess: () => {
      // Cross-module invalidation updates Operation Timeline audit records.
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}

/** Updates Caddy/frp environment access policy or paused state. */
export function useUpdateProjectEnv(workspaceId: string, projectId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      envName,
      accessPolicy,
      paused,
    }: {
      envName: string;
      accessPolicy?: ProjectEnvRecord['accessPolicy'];
      paused?: boolean;
    }) => {
      updateWorkbenchDataset((draft) => {
        const project = draft.projects.find((p) => p.id === projectId);
        const env = project?.envs.find((e) => e.name === envName);
        if (!env) return;
        if (accessPolicy !== undefined) env.accessPolicy = accessPolicy;
        if (paused !== undefined) env.paused = paused;
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: projectKeys.detail(workspaceId, projectId) });
    },
  });
}

/** Submits a unified release preflight into the human approval queue without auto-deploying. */
export function useSubmitReleasePreflight(workspaceId: string, projectId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const approvalId = `opr_01j8${Math.random().toString(36).slice(2, 6)}`;
      updateWorkbenchDataset((draft) => {
        const project = draft.projects.find((p) => p.id === projectId);
        if (!project) return;
        draft.approvals.unshift({
          id: approvalId,
          title: `预演发布 ${project.name}（${project.branch}）`,
          risk: 'high',
          riskLabel: '高危 · 生产',
          status: 'pending',
          projectId: project.id,
          projectName: project.name,
          env: `生产环境 · ${project.envs[0]?.host ?? 'hk-vps-01'}`,
          agent: '小克 · 控制台发起',
          device: 'Web 控制台',
          requestedAt: '刚刚',
          preflightVersion: '预演 #1 · 参数已锁定',
          dataRisk: '执行前自动创建 PostgreSQL 快照，迁移失败不自动 DROP 表。',
          rollbackPlan: '可一键回滚至上一个已验证容器镜像版本。',
          impacted: [project.envs[0]?.domain ?? '生产服务容器', 'Caddy 反向代理平滑重载'],
          diff: [
            { kind: 'ctx', text: `  project: ${project.name} (${project.id})` },
            { kind: 'del', text: `- current_version: ${project.envs[0]?.version ?? 'v1.0.0'}` },
            { kind: 'add', text: `+ target_branch: ${project.branch} (verified build)` },
            { kind: 'mod', text: '~ caddy_reload: zero-downtime graceful switch' },
          ],
        });
      });
      return approvalId;
    },
    onSuccess: () => {
      // Cross-module invalidation updates Shell alert badge, Overview spotlight, and Operations queue.
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}
