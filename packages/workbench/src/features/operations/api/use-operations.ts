import { cancelBackgroundTask } from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import { mapApiTaskToRecord } from '../../../core/task-adapter';
import {
  type ApprovalRecord,
  type BackgroundTaskRecord,
  type HostResourcePoint,
  readWorkbenchDataset,
  updateWorkbenchDataset,
} from '../../../core/workbench-store';
import { backgroundTasksQueryOptions } from './operations.queries';
import { operationsKeys } from './query-keys';

export interface OperationsPreviewPayload {
  approvals: ApprovalRecord[];
  hostResources: HostResourcePoint[];
}

/** Fetches preview approvals (M3) and host telemetry (M2) alongside real River tasks. */
export function useOperationsPreview(workspaceId: string) {
  return useQuery<OperationsPreviewPayload>({
    queryKey: [...operationsKeys.center(workspaceId), 'preview'] as const,
    enabled: Boolean(workspaceId),
    queryFn: async () => {
      const data = readWorkbenchDataset();
      return {
        approvals: data.approvals,
        hostResources: data.hostResources,
      };
    },
  });
}

/** Queries real River-backed background tasks from GET /api/v1/workspaces/{workspaceId}/tasks. */
export function useBackgroundTasks(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    ...backgroundTasksQueryOptions(client, workspaceId),
    select: (items): BackgroundTaskRecord[] => items.map(mapApiTaskToRecord),
  });
}

/** Requests cancellation on a queued or running River background task via POST /tasks/{id}/cancel. */
export function useCancelBackgroundTask(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (taskId: string) =>
      cancelBackgroundTask({
        client,
        path: { workspaceId, taskId },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: operationsKeys.all(workspaceId) });
      // Cross-module invalidation updates Idea Pool running badges and Shell counts.
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'ideas'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'shell'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'overview'] });
    },
  });
}

/** Records a preview human approval decision (M3 placeholder). */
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
        item.preflightVersion =
          decision === 'approved'
            ? '预演 #3 · 已核销放行'
            : decision === 'rejected'
              ? '预演 #3 · 已人工拒绝'
              : '预演 #3 · 已撤回待重新确认';
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: operationsKeys.all(workspaceId) });
    },
  });
}
