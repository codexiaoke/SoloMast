import {
  acknowledgeNotification,
  type CreateNotificationChannelRequest,
  createNotificationChannel,
  deleteNotificationChannel,
  listNotificationChannels,
  listNotificationDeliveries,
  listNotifications,
  markAllNotificationsRead,
  markNotificationRead,
  type NotificationCategory,
  type NotificationDeliveryStatus,
  retryNotificationDelivery,
  testNotificationChannel,
  type UpdateNotificationChannelRequest,
  updateNotificationChannel,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import { useToastStore } from '../../../shared/hooks/use-toast';
import { notifyKeys } from './query-keys';

export interface NotificationInboxQuery {
  workspaceFilter?: string;
  category?: NotificationCategory;
  unreadOnly?: boolean;
  limit?: number;
  offset?: number;
}

/** Fetches the signed-in user's unread count for the topbar bell badge. */
export function useNotificationUnreadCount(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: notifyKeys.unreadBadge(workspaceId),
    enabled: Boolean(workspaceId),
    refetchInterval: 60_000,
    queryFn: ({ signal }) =>
      listNotifications({ client, query: { unreadOnly: true, limit: 1 }, signal }),
  });
}

/** Fetches paginated cross-workspace inbox messages for the notification drawer. */
export function useNotificationInbox(
  workspaceId: string,
  filter: NotificationInboxQuery,
  enabled: boolean,
) {
  const client = useApiClient();
  const normalized = {
    workspaceFilter: filter.workspaceFilter || undefined,
    category: filter.category || undefined,
    unreadOnly: filter.unreadOnly || undefined,
    limit: filter.limit ?? 30,
    offset: filter.offset ?? 0,
  };
  return useQuery({
    queryKey: notifyKeys.inbox(workspaceId, normalized),
    enabled: Boolean(workspaceId) && enabled,
    queryFn: ({ signal }) =>
      listNotifications({
        client,
        query: {
          workspaceId: normalized.workspaceFilter,
          category: normalized.category,
          unreadOnly: normalized.unreadOnly,
          limit: normalized.limit,
          offset: normalized.offset,
        },
        signal,
      }),
  });
}

/** Marks a single in-app notification as read. */
export function useMarkNotificationRead(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (notificationId: string) =>
      markNotificationRead({ client, path: { notificationId } }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: notifyKeys.all(workspaceId) });
    },
  });
}

/** Acknowledges an in-app notification and marks it read. */
export function useAcknowledgeNotification(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (notificationId: string) =>
      acknowledgeNotification({ client, path: { notificationId } }),
    onSuccess: () => {
      toast('已确认该通知');
      void queryClient.invalidateQueries({ queryKey: notifyKeys.all(workspaceId) });
    },
  });
}

/** Marks all unread notifications (optionally filtered to one workspace) as read. */
export function useMarkAllNotificationsRead(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (scopeWorkspaceId?: string) =>
      markAllNotificationsRead({
        client,
        body: scopeWorkspaceId ? { workspaceId: scopeWorkspaceId } : undefined,
      }),
    onSuccess: (res) => {
      toast(res.updated > 0 ? `已将 ${res.updated} 条通知标为已读` : '当前没有未读通知');
      void queryClient.invalidateQueries({ queryKey: notifyKeys.all(workspaceId) });
    },
  });
}

/** Lists configured notification channels in the active workspace. */
export function useNotificationChannels(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    queryKey: notifyKeys.channels(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }) => listNotificationChannels({ client, path: { workspaceId }, signal }),
  });
}

/** Creates an encrypted external notification channel. */
export function useCreateNotificationChannel(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (body: CreateNotificationChannelRequest) =>
      createNotificationChannel({ client, path: { workspaceId }, body }),
    onSuccess: (ch) => {
      toast(`已添加通知渠道「${ch.name}」`);
      void queryClient.invalidateQueries({ queryKey: notifyKeys.channels(workspaceId) });
    },
  });
}

/** Updates a notification channel's routing rules, enabled state, or credentials. */
export function useUpdateNotificationChannel(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: ({
      channelId,
      body,
    }: {
      channelId: string;
      body: UpdateNotificationChannelRequest;
    }) => updateNotificationChannel({ client, path: { workspaceId, channelId }, body }),
    onSuccess: (ch) => {
      toast(`已更新渠道「${ch.name}」`);
      void queryClient.invalidateQueries({ queryKey: notifyKeys.channels(workspaceId) });
    },
  });
}

/** Deletes a notification channel inside the active workspace. */
export function useDeleteNotificationChannel(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (channelId: string) =>
      deleteNotificationChannel({ client, path: { workspaceId, channelId } }),
    onSuccess: () => {
      toast('已删除通知渠道');
      void queryClient.invalidateQueries({ queryKey: notifyKeys.all(workspaceId) });
    },
  });
}

/** Sends a synchronous connectivity test notification through a channel. */
export function useTestNotificationChannel(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (channelId: string) =>
      testNotificationChannel({ client, path: { workspaceId, channelId } }),
    onSuccess: (delivery) => {
      toast(
        delivery.status === 'succeeded'
          ? `测试消息投递成功 (HTTP ${delivery.httpStatus})`
          : `测试投递失败：${delivery.errorMessage || '请检查渠道配置'}`,
      );
      void queryClient.invalidateQueries({ queryKey: notifyKeys.all(workspaceId) });
    },
  });
}

/** Lists paginated external delivery logs in the active workspace. */
export function useNotificationDeliveries(
  workspaceId: string,
  filter: { channelId?: string; status?: NotificationDeliveryStatus; limit?: number },
) {
  const client = useApiClient();
  const normalized = {
    channelId: filter.channelId || undefined,
    status: filter.status || undefined,
    limit: filter.limit ?? 40,
  };
  return useQuery({
    queryKey: notifyKeys.deliveries(workspaceId, normalized),
    enabled: Boolean(workspaceId),
    queryFn: ({ signal }) =>
      listNotificationDeliveries({
        client,
        path: { workspaceId },
        query: normalized,
        signal,
      }),
  });
}

/** Re-enqueues a failed external delivery onto the background notify queue. */
export function useRetryNotificationDelivery(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  const toast = useToastStore((s) => s.show);
  return useMutation({
    mutationFn: (deliveryId: string) =>
      retryNotificationDelivery({ client, path: { workspaceId, deliveryId } }),
    onSuccess: () => {
      toast('已重新加入后台投递队列');
      void queryClient.invalidateQueries({ queryKey: notifyKeys.all(workspaceId) });
    },
  });
}
