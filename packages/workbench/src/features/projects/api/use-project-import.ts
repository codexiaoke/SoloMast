import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  type ImportCandidateRecord,
  readPlatformV1Dataset,
  updatePlatformV1Dataset,
} from '../../../core/platform-store';
import { updateWorkbenchDataset } from '../../../core/workbench-store';
import { projectKeys } from './query-keys';

export interface ManualProjectInput {
  name: string;
  goal: string;
  repo: string;
  sourceMode: 'git' | 'local' | 'standalone';
}

/** Reads discovered local directories, Git remotes, and running containers awaiting project import. */
export function useImportCandidates(workspaceId: string) {
  return useQuery<ImportCandidateRecord[]>({
    queryKey: [...projectKeys.all(workspaceId), 'import-candidates'] as const,
    queryFn: async () => readPlatformV1Dataset().importCandidates,
  });
}

/** Imports a discovered candidate as a new project or merges it idempotently into an existing match. */
export function useConfirmCandidateImport(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (candidateId: string) => {
      let targetProjectId = '';
      let merged = false;
      updatePlatformV1Dataset((draft) => {
        const candidate = draft.importCandidates.find((c) => c.id === candidateId);
        if (!candidate || candidate.imported) return;
        candidate.imported = true;
        if (candidate.duplicateOfProjectId) {
          targetProjectId = candidate.duplicateOfProjectId;
          merged = true;
          return;
        }
        const newId = `prj_01j8${Math.random().toString(36).slice(2, 6)}`;
        targetProjectId = newId;
        updateWorkbenchDataset((wb) => {
          wb.projects.push({
            id: newId,
            name: candidate.name,
            tone: candidate.sourceKind === '运行中容器' ? 'emerald' : 'cyan',
            stage: '已接入 · 待整理记忆',
            stageGroup: 'active',
            stageTone: 'accent',
            progress: 15,
            doneTasks: 1,
            totalTasks: 6,
            goal: `通过「${candidate.sourceKind}」接回历史项目（${candidate.location}）`,
            agentName: '待指派 Agent',
            agentDevice: 'MacBook Pro',
            hostSummary: candidate.location,
            updatedAt: '刚刚接入',
            repo: candidate.location,
            branch: candidate.branch,
            syncWarning: '',
            handover: {
              updatedBy: '小克 · 老项目接回',
              updatedAt: '刚刚',
              goal: `整理 ${candidate.name} 的当前线上状态与下一版迭代目标。`,
              acceptanceItems: ['核对历史源码分支与生产环境配置', '补充关键架构决策避免重复返工'],
              done: `已从 ${candidate.sourceKind} 完成去重接入。`,
              next: '分配受限 Agent 凭证或补充首批研发任务。',
              openIssues: '暂无。',
            },
            decisions: [],
            tasks: [
              {
                id: `t_${Math.random().toString(36).slice(2, 5)}`,
                title: '补齐项目交接摘要与当前线上版本登记',
                status: 'todo',
                priority: '中',
                owner: '小克',
                due: '2026-12-31',
              },
            ],
            agents: [],
            envs: [],
          });
        });
      });

      if (merged && targetProjectId) {
        updateWorkbenchDataset((wb) => {
          const existing = wb.projects.find((p) => p.id === targetProjectId);
          if (existing) {
            existing.updatedAt = '刚刚合并目录';
          }
        });
      }
      return { targetProjectId, merged };
    },
    onSuccess: () => {
      // Cross-module invalidation updates Sidebar project list and Overview matrix.
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}

/** Registers a standalone project manually even when no Git repository or server is attached yet. */
export function useRegisterManualProject(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: ManualProjectInput) => {
      const newId = `prj_01j8${Math.random().toString(36).slice(2, 6)}`;
      updateWorkbenchDataset((wb) => {
        wb.projects.push({
          id: newId,
          name: input.name,
          tone: 'indigo',
          stage: '已登记 · 规划中',
          stageGroup: 'active',
          stageTone: 'accent',
          progress: 5,
          doneTasks: 0,
          totalTasks: 4,
          goal: input.goal,
          agentName: '无活跃 Agent',
          agentDevice: '本地空间',
          hostSummary: input.sourceMode === 'standalone' ? '纯项目记忆 / 反馈管理' : input.repo,
          updatedAt: '刚刚登记',
          repo: input.repo || '暂未绑定仓库（可随时补充）',
          branch: 'main',
          syncWarning: '',
          handover: {
            updatedBy: '小克 · 手动登记',
            updatedAt: '刚刚',
            goal: input.goal,
            acceptanceItems: ['明确首版目标与关键交付节点'],
            done: '已在工作台建档。',
            next: '按需拆解任务或接入仓库与服务器。',
            openIssues: '暂无。',
          },
          decisions: [],
          tasks: [],
          agents: [],
          envs: [],
        });
      });
      return newId;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}
