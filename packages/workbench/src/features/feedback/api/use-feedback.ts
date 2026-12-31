import {
  type ConvertFeedbackToTaskRequest,
  type CreateFeedbackItemRequest,
  convertFeedbackToTask,
  createFeedbackItem,
  deleteFeedbackItem,
  type FeedbackCategory,
  type FeedbackSource,
  type FeedbackStatus,
  getPublicFeedbackPortal,
  listFeedbackItems,
  listFeedbackPortals,
  listProjects,
  type SubmitPublicFeedbackRequest,
  submitPublicFeedback,
  trackPublicFeedback,
  type UpdateFeedbackItemRequest,
  type UpsertFeedbackPortalRequest,
  updateFeedbackItem,
  upsertFeedbackPortal,
  upvotePublicFeedback,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import { useToastStore } from '../../../shared/hooks/use-toast';
import { feedbackKeys } from './query-keys';

export interface FeedbackListQuery {
  projectId?: string;
  status?: FeedbackStatus;
  category?: FeedbackCategory;
  source?: FeedbackSource;
  q?: string;
  limit?: number;
  offset?: number;
}

/** Lists projects in the current workspace for feedback filtering and portal configuration. */
export function useFeedbackProjects(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'projects', 'feedback-selector'],
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }) =>
      listProjects({ client, path: { workspaceId }, query: { limit: 100 }, signal }),
  });
}

/** Lists project feedback portal configurations for the workspace. */
export function useFeedbackPortals(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: feedbackKeys.portals(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }) => listFeedbackPortals({ client, path: { workspaceId }, signal }),
  });
}

/** Enables or updates a project's opt-in public feedback portal. */
export function useUpsertFeedbackPortal(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: ({ projectId, body }: { projectId: string; body: UpsertFeedbackPortalRequest }) =>
      upsertFeedbackPortal({ client, path: { workspaceId, projectId }, body }),
    onSuccess: (portal) => {
      toast(portal.enabled ? '公开反馈页已启用' : '公开反馈页已停用');
      void queryClient.invalidateQueries({ queryKey: feedbackKeys.portals(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: feedbackKeys.publicPortal(portal.slug) });
    },
  });
}

/** Queries filtered workspace feedback items. */
export function useFeedbackItems(workspaceId: string, query: FeedbackListQuery) {
  const client = useApiClient();
  const normalized = {
    projectId: query.projectId || undefined,
    status: query.status || undefined,
    category: query.category || undefined,
    source: query.source || undefined,
    q: query.q?.trim() || undefined,
    limit: query.limit ?? 50,
    offset: query.offset ?? 0,
  };
  return useQuery({
    queryKey: feedbackKeys.items(workspaceId, normalized),
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }) =>
      listFeedbackItems({ client, path: { workspaceId }, query: normalized, signal }),
  });
}

/** Records a manual or API feedback item inside the workspace. */
export function useCreateFeedbackItem(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (body: CreateFeedbackItemRequest) =>
      createFeedbackItem({ client, path: { workspaceId }, body }),
    onSuccess: () => {
      toast('已录入用户反馈');
      void queryClient.invalidateQueries({ queryKey: feedbackKeys.all(workspaceId) });
    },
  });
}

/** Updates feedback triage status, public reply, internal notes, release version, or merge target. */
export function useUpdateFeedbackItem(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: ({ feedbackId, body }: { feedbackId: string; body: UpdateFeedbackItemRequest }) =>
      updateFeedbackItem({ client, path: { workspaceId, feedbackId }, body }),
    onSuccess: () => {
      toast('反馈已更新');
      void queryClient.invalidateQueries({ queryKey: feedbackKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: ['public', 'feedback'] });
    },
  });
}

/** Converts a feedback item into a linked project work item and refreshes both domains. */
export function useConvertFeedbackToTask(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: ({
      feedbackId,
      body,
    }: {
      feedbackId: string;
      body?: ConvertFeedbackToTaskRequest;
    }) => convertFeedbackToTask({ client, path: { workspaceId, feedbackId }, body }),
    onSuccess: () => {
      toast('已转为项目工作项并关联进度');
      // Cross-module invalidation keeps feedback inbox, project tasks, and public board aligned.
      void queryClient.invalidateQueries({ queryKey: feedbackKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'projects'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'work-items'] });
      void queryClient.invalidateQueries({ queryKey: ['public', 'feedback'] });
    },
  });
}

/** Deletes a feedback item inside the workspace. */
export function useDeleteFeedbackItem(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (feedbackId: string) =>
      deleteFeedbackItem({ client, path: { workspaceId, feedbackId } }),
    onSuccess: () => {
      toast('已删除反馈');
      void queryClient.invalidateQueries({ queryKey: feedbackKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: ['public', 'feedback'] });
    },
  });
}

/** Loads an enabled public feedback portal and its explicitly published roadmap items without login. */
export function usePublicFeedbackPortal(slug: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: feedbackKeys.publicPortal(slug),
    enabled: Boolean(slug),
    retry: false,
    staleTime: 0,
    gcTime: 0,
    meta: { skipAuthRedirect: true },
    queryFn: ({ signal }) =>
      getPublicFeedbackPortal({ client, credentials: 'omit', path: { slug }, signal }),
  });
}

/** Submits anonymous feedback and returns the one-time tracking token. */
export function useSubmitPublicFeedback(slug: string) {
  const client = useApiClient();
  return useMutation({
    meta: { skipAuthRedirect: true },
    mutationFn: (body: SubmitPublicFeedbackRequest) =>
      submitPublicFeedback({ client, credentials: 'omit', path: { slug }, body }),
  });
}

/** Tracks an anonymous submission by its secret tracking token. */
export function useTrackPublicFeedback(slug: string, token: string) {
  const client = useApiClient();
  const clean = token.trim();
  return useQuery({
    queryKey: feedbackKeys.publicTrack(slug, clean),
    enabled: Boolean(slug) && clean.length >= 16,
    retry: false,
    staleTime: 0,
    gcTime: 0,
    meta: { skipAuthRedirect: true },
    queryFn: ({ signal }) =>
      trackPublicFeedback({
        client,
        credentials: 'omit',
        path: { slug },
        query: { token: clean },
        signal,
      }),
  });
}

/** Toggles an anonymous upvote on a published public feedback item. */
export function useUpvotePublicFeedback(slug: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    meta: { skipAuthRedirect: true },
    mutationFn: (feedbackId: string) =>
      upvotePublicFeedback({ client, credentials: 'omit', path: { slug, feedbackId } }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: feedbackKeys.publicPortal(slug) });
    },
  });
}
