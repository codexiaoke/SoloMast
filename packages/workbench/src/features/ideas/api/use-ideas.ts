import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  type IdeaRecord,
  readWorkbenchDataset,
  updateWorkbenchDataset,
} from '../../../core/workbench-store';
import { ideasKeys } from './query-keys';

export interface CreateIdeaInput {
  title: string;
  category: string;
  tags: string[];
  summary: string;
}

/** Reads workspace-scoped ideas and their multi-version research reports. */
export function useIdeasList(workspaceId: string) {
  return useQuery<IdeaRecord[]>({
    queryKey: ideasKeys.list(workspaceId),
    queryFn: async () => readWorkbenchDataset().ideas,
  });
}

/** Appends a newly captured idea record to the workspace pool. */
export function useCreateIdea(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: CreateIdeaInput) => {
      const id = `idea_01j8${Math.random().toString(36).slice(2, 6)}`;
      updateWorkbenchDataset((draft) => {
        draft.ideas.unshift({
          id,
          title: input.title,
          category: input.category,
          tags: input.tags.length > 0 ? input.tags : ['待分类'],
          starred: false,
          researchStatus: 'none',
          researchLabel: '仅记录 · 未调研',
          updatedAt: '刚刚',
          convertedProjectId: null,
          summary: input.summary,
          reports: [],
        });
      });
      return id;
    },
    onSuccess: () => {
      // Refresh both idea list and shell command palette index for the active workspace.
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}

/** Toggles starred priority on an idea record. */
export function useToggleIdeaStar(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (ideaId: string) => {
      updateWorkbenchDataset((draft) => {
        const target = draft.ideas.find((i) => i.id === ideaId);
        if (target) target.starred = !target.starred;
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ideasKeys.list(workspaceId) });
    },
  });
}

/** Launches an on-demand cloud research task bound strictly to the chosen idea. */
export function useTriggerIdeaResearch(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ ideaId, modeLabel }: { ideaId: string; modeLabel: string }) => {
      updateWorkbenchDataset((draft) => {
        const idea = draft.ideas.find((i) => i.id === ideaId);
        if (!idea) return;
        idea.researchStatus = 'running';
        idea.researchLabel = `${modeLabel}中 · 15%`;
        idea.updatedAt = '正在后台运行';
        draft.tasks.unshift({
          id: `tsk_01j8${Math.random().toString(36).slice(2, 6)}`,
          title: `想法池${modeLabel}：${idea.title.slice(0, 22)}`,
          projectId: null,
          projectName: `想法池 · ${idea.id}`,
          type: '云端调研',
          device: 'hk-vps-01（内置 Harness）',
          status: 'running',
          statusLabel: '运行中 · 检索来源 15%',
          progress: 15,
          lockInfo: '无资源锁 · 关闭浏览器后仍在云端运行',
          updatedAt: '刚刚',
          steps: [
            { no: 1, name: '锁定想法资料与权限边界', state: 'done', note: '刚刚' },
            { no: 2, name: '抓取开源与定价一手资料', state: 'active', note: '进行中' },
            { no: 3, name: '生成可溯源版本报告', state: 'pending', note: '等待中' },
          ],
        });
      });
    },
    onSuccess: () => {
      // Cross-module invalidation updates Operations background tasks and Shell badges.
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}

/** Idempotently converts an idea into a formal project, preserving prior research context. */
export function useConvertIdeaToProject(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (ideaId: string) => {
      let targetProjectId = '';
      updateWorkbenchDataset((draft) => {
        const idea = draft.ideas.find((i) => i.id === ideaId);
        if (!idea) return;
        if (idea.convertedProjectId) {
          targetProjectId = idea.convertedProjectId;
          return;
        }
        const projectId = `prj_01j8${Math.random().toString(36).slice(2, 6)}`;
        targetProjectId = projectId;
        idea.convertedProjectId = projectId;
        idea.researchStatus = 'converted';
        idea.researchLabel = `已转项目 → ${projectId}`;
        idea.updatedAt = '刚刚立项';

        draft.projects.push({
          id: projectId,
          name: idea.title.slice(0, 18),
          tone: 'indigo',
          stage: '已立项 · 需求整理',
          stageGroup: 'active',
          stageTone: 'accent',
          progress: 10,
          doneTasks: 1,
          totalTasks: 10,
          goal: idea.summary,
          agentName: '待指派 Agent',
          agentDevice: 'hk-vps-01',
          hostSummary: '尚未绑定生产主机',
          updatedAt: '刚刚',
          repo: '待绑定 Git 仓库',
          branch: 'main',
          syncWarning: '',
          handover: {
            updatedBy: '小克 · 想法池转立项',
            updatedAt: '刚刚',
            goal: idea.summary,
            acceptanceItems: ['已携带想法池调研结论进入项目记忆', '待确认 MVP 核心接口与上线域名'],
            done: `由想法 ${idea.id} 幂等立项，继承 ${idea.reports.length} 份历史调研报告。`,
            next: '补充仓库地址并为首批研发任务分配 Agent 临时权限。',
            openIssues: '暂无。',
          },
          decisions: [],
          tasks: [
            {
              id: `t_${Math.random().toString(36).slice(2, 5)}`,
              title: '复核调研结论并拆解 MVP 任务清单',
              status: 'todo',
              priority: '高',
              owner: '小克',
              due: '2026-12-31',
            },
          ],
          agents: [],
          envs: [],
        });
      });
      return targetProjectId;
    },
    onSuccess: () => {
      // Cross-module invalidation refreshes Sidebar project list, Overview matrix, and Idea Pool.
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}
