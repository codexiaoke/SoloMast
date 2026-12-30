import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  type FeedbackItemRecord,
  readPlatformV1Dataset,
  updatePlatformV1Dataset,
} from '../../../core/platform-store';
import { updateWorkbenchDataset } from '../../../core/workbench-store';
import { feedbackKeys } from './query-keys';

export interface PublicFeedbackInput {
  projectSlug: string;
  category: FeedbackItemRecord['category'];
  title: string;
  detail: string;
  reporter: string;
}

/** Reads workspace-scoped user feedback items collected from public portals or open API. */
export function useFeedbackInbox(workspaceId: string) {
  return useQuery<FeedbackItemRecord[]>({
    queryKey: feedbackKeys.list(workspaceId),
    queryFn: async () => readPlatformV1Dataset().feedbacks,
  });
}

/** Reads public feedback items for a specific project slug without requiring console login. */
export function usePublicFeedbackBoard(projectSlug: string) {
  return useQuery<FeedbackItemRecord[]>({
    queryKey: feedbackKeys.publicSlug(projectSlug),
    queryFn: async () =>
      readPlatformV1Dataset().feedbacks.filter(
        (item) => item.projectSlug.toLowerCase() === projectSlug.toLowerCase(),
      ),
  });
}

/** Converts a user feedback item into an actionable project task and updates its public status. */
export function useConvertFeedbackToTask(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (feedbackId: string) => {
      let projectId = '';
      let taskTitle = '';
      let taskId = '';
      updatePlatformV1Dataset((draft) => {
        const item = draft.feedbacks.find((f) => f.id === feedbackId);
        if (!item || item.linkedTaskId) return;
        taskId = `t_fbk_${Math.random().toString(36).slice(2, 5)}`;
        projectId = item.projectId;
        taskTitle = `[反馈 ${item.trackingCode}] ${item.title}`;
        item.linkedTaskId = taskId;
        item.status = 'in_progress';
        item.publicReply = `已转为开发任务 ${taskId}，新版本发布后将自动更新此查询页进度。`;
      });
      if (projectId && taskId) {
        updateWorkbenchDataset((wb) => {
          const project = wb.projects.find((p) => p.id === projectId);
          if (!project) return;
          project.tasks.unshift({
            id: taskId,
            title: taskTitle,
            status: 'todo',
            priority: '高',
            owner: '小克',
            due: '2026-12-31',
          });
          project.totalTasks += 1;
        });
      }
      return { projectId, taskId };
    },
    onSuccess: () => {
      // Cross-module invalidation updates Project task ledger, Overview metrics, and public board.
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
      void queryClient.invalidateQueries({ queryKey: ['public', 'feedback'] });
    },
  });
}

/** Marks a feedback item as shipped with a release version so anonymous visitors see progress. */
export function useMarkFeedbackShipped(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ feedbackId, version }: { feedbackId: string; version: string }) => {
      updatePlatformV1Dataset((draft) => {
        const item = draft.feedbacks.find((f) => f.id === feedbackId);
        if (!item) return;
        item.status = 'shipped';
        item.shippedVersion = version;
        item.publicReply = `已随 ${version} 正式发布上线，感谢你的反馈！`;
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
      void queryClient.invalidateQueries({ queryKey: ['public', 'feedback'] });
    },
  });
}

/** Submits anonymous visitor feedback and returns an exclusive login-free tracking code. */
export function useSubmitPublicFeedback() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: PublicFeedbackInput) => {
      const code = `${input.projectSlug.slice(0, 2).toUpperCase()}-2026-${Math.random()
        .toString(36)
        .slice(2, 6)
        .toUpperCase()}`;
      const record: FeedbackItemRecord = {
        id: `fbk_01j8${Math.random().toString(36).slice(2, 6)}`,
        trackingCode: code,
        projectId: input.projectSlug === 'snapbilling' ? 'prj_01j8s9b' : 'prj_01j8m2p',
        projectSlug: input.projectSlug,
        projectName: input.projectSlug === 'snapbilling' ? 'SnapBilling' : 'MailPulse',
        category: input.category,
        title: input.title,
        detail: input.detail,
        reporter: input.reporter || '匿名访客（独立公开页）',
        createdAt: '刚刚',
        status: 'triage',
        linkedTaskId: null,
        shippedVersion: null,
        publicReply: '已收录至开发者反馈中心，你可以随时凭专属查询码回来查看修复与发布进度。',
      };
      updatePlatformV1Dataset((draft) => {
        draft.feedbacks.unshift(record);
      });
      return record;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['public', 'feedback'] });
    },
  });
}
