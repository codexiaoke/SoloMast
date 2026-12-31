import {
  type ConvertErrorToTaskRequest,
  convertErrorToTask,
  deleteErrorIssue,
  type ErrorIssueStatus,
  type ErrorLevel,
  type ErrorPlatform,
  getErrorIssue,
  listErrorIssues,
  listErrorSources,
  listProjects,
  rotateErrorSourceKey,
  sendTestErrorEvent,
  type UpdateErrorIssueRequest,
  type UpsertErrorSourceRequest,
  updateErrorIssue,
  upsertErrorSource,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import { useToastStore } from '../../../shared/hooks/use-toast';
import { errorKeys } from './query-keys';

export interface ErrorIssueListQuery {
  projectId?: string;
  status?: ErrorIssueStatus;
  level?: ErrorLevel;
  platform?: ErrorPlatform;
  environment?: string;
  includeTest?: boolean;
  q?: string;
  limit?: number;
  offset?: number;
}

/** Lists projects in the workspace for error filtering and SDK source configuration. */
export function useErrorProjects(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: [workspaceId, 'projects', 'error-selector'],
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }) =>
      listProjects({ client, path: { workspaceId }, query: { limit: 100 }, signal }),
  });
}

/** Lists per-project error tracking sources and today's ingestion quota telemetry. */
export function useErrorSources(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: errorKeys.sources(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }) => listErrorSources({ client, path: { workspaceId }, signal }),
  });
}

/** Enables or updates a project's error tracking configuration. */
export function useUpsertErrorSource(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: ({ projectId, body }: { projectId: string; body: UpsertErrorSourceRequest }) =>
      upsertErrorSource({ client, path: { workspaceId, projectId }, body }),
    onSuccess: (res) => {
      toast(res.source.enabled ? '异常采集配置已保存' : '已暂停该项目异常采集');
      void queryClient.invalidateQueries({ queryKey: errorKeys.sources(workspaceId) });
    },
  });
}

/** Rotates a project's ingest key and immediately invalidates the previous key. */
export function useRotateErrorSourceKey(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (projectId: string) =>
      rotateErrorSourceKey({ client, path: { workspaceId, projectId } }),
    onSuccess: () => {
      toast('已轮换上报密钥，请及时保存新密钥');
      void queryClient.invalidateQueries({ queryKey: errorKeys.sources(workspaceId) });
    },
  });
}

/** Sends a synthetic test error event directly from the panel to verify end-to-end collection. */
export function useSendTestErrorEvent(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (projectId: string) =>
      sendTestErrorEvent({ client, path: { workspaceId, projectId } }),
    onSuccess: (res) => {
      toast(`测试异常已写入 (${res.shortCode})，开启「显示测试事件」即可查看`);
      void queryClient.invalidateQueries({ queryKey: errorKeys.all(workspaceId) });
    },
  });
}

/** Lists filtered error issues and workspace error health metrics. */
export function useErrorIssues(workspaceId: string, query: ErrorIssueListQuery) {
  const client = useApiClient();
  const normalized = {
    projectId: query.projectId || undefined,
    status: query.status || undefined,
    level: query.level || undefined,
    platform: query.platform || undefined,
    environment: query.environment || undefined,
    includeTest: query.includeTest || undefined,
    q: query.q?.trim() || undefined,
    limit: query.limit ?? 50,
    offset: query.offset ?? 0,
  };
  return useQuery({
    queryKey: errorKeys.issues(workspaceId, normalized),
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }) =>
      listErrorIssues({ client, path: { workspaceId }, query: normalized, signal }),
  });
}

/** Loads a single error issue along with its recent sanitized event occurrences. */
export function useErrorIssueDetail(workspaceId: string, issueId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: errorKeys.detail(workspaceId, issueId),
    enabled: Boolean(workspaceId) && Boolean(issueId),
    queryFn: ({ signal }) => getErrorIssue({ client, path: { workspaceId, issueId }, signal }),
  });
}

/** Updates an error issue's status, resolved release, linked commit, or triage notes. */
export function useUpdateErrorIssue(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: ({ issueId, body }: { issueId: string; body: UpdateErrorIssueRequest }) =>
      updateErrorIssue({ client, path: { workspaceId, issueId }, body }),
    onSuccess: (updated) => {
      toast(`已更新 ${updated.shortCode}`);
      void queryClient.invalidateQueries({ queryKey: errorKeys.all(workspaceId) });
    },
  });
}

/** Converts an error issue into a real project work item. */
export function useConvertErrorToTask(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: ({ issueId, body }: { issueId: string; body?: ConvertErrorToTaskRequest }) =>
      convertErrorToTask({ client, path: { workspaceId, issueId }, body }),
    onSuccess: (updated) => {
      toast(`已转为项目任务 (${updated.shortCode})`);
      void queryClient.invalidateQueries({ queryKey: errorKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'work-items'] });
    },
  });
}

/** Deletes an error issue inside the workspace. */
export function useDeleteErrorIssue(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (issueId: string) => deleteErrorIssue({ client, path: { workspaceId, issueId } }),
    onSuccess: () => {
      toast('已删除异常记录');
      void queryClient.invalidateQueries({ queryKey: errorKeys.all(workspaceId) });
    },
  });
}
