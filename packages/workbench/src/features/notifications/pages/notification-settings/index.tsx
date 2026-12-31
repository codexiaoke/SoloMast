import type { NotificationChannel, NotificationDeliveryStatus } from '@solomast/api-client';
import { useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { PlusIcon } from '../../../../shared/components/icons/glyphs';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { cn } from '../../../../shared/lib/cn';
import {
  useCreateNotificationChannel,
  useDeleteNotificationChannel,
  useNotificationChannels,
  useNotificationDeliveries,
  useRetryNotificationDelivery,
  useTestNotificationChannel,
  useUpdateNotificationChannel,
} from '../../api/use-notifications';
import { ChannelDialog } from './dialogs/channel-dialog';
import { ChannelList } from './sections/channel-list';
import { DeliveryList } from './sections/delivery-list';

function errorMessage(err: unknown): string {
  if (err && typeof err === 'object' && 'message' in err && typeof err.message === 'string') {
    return err.message;
  }
  return '保存失败，请检查配置格式与地址是否合法。';
}

/** Workspace notification channels and external delivery audit center mounted under /settings?tab=notifications. */
export function NotificationSettingsPage() {
  const { workspace } = useWorkspace();
  const [section, setSection] = useState<'channels' | 'deliveries'>('channels');
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<NotificationChannel | null>(null);
  const [formError, setFormError] = useState('');
  const [channelFilter, setChannelFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');

  const channelsQuery = useNotificationChannels(workspace.id);
  const deliveriesQuery = useNotificationDeliveries(workspace.id, {
    channelId: channelFilter || undefined,
    status: (statusFilter || undefined) as NotificationDeliveryStatus | undefined,
  });
  const createChannel = useCreateNotificationChannel(workspace.id);
  const updateChannel = useUpdateNotificationChannel(workspace.id);
  const deleteChannel = useDeleteNotificationChannel(workspace.id);
  const testChannel = useTestNotificationChannel(workspace.id);
  const retryDelivery = useRetryNotificationDelivery(workspace.id);

  const channels = channelsQuery.data?.items ?? [];
  const deliveries = deliveriesQuery.data?.items ?? [];

  const openModal = (target: NotificationChannel | null) => {
    setEditing(target);
    setFormError('');
    setDialogOpen(true);
  };

  return (
    <PageShell
      title="通知渠道"
      description="统一配置飞书、Webhook、Resend 与 SMTP 外部推送渠道，并追踪后台队列投递结果。"
      actions={
        <Button onClick={() => openModal(null)}>
          <PlusIcon size={13} />
          新增渠道
        </Button>
      }
    >
      <div className="inline-flex w-fit rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-0.5">
        {(['channels', 'deliveries'] as const).map((tab) => (
          <button
            key={tab}
            type="button"
            onClick={() => setSection(tab)}
            className={cn(
              'cursor-pointer rounded-[var(--sm-radius-sm)] px-3 py-1.5 text-[12.5px] font-medium transition-colors',
              section === tab
                ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                : 'text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
            )}
          >
            {tab === 'channels'
              ? `外部渠道 (${channels.length})`
              : `投递日志 (${deliveriesQuery.data?.total ?? 0})`}
          </button>
        ))}
      </div>

      {section === 'channels' ? (
        <ChannelList
          channels={channels}
          loading={channelsQuery.isLoading}
          testingId={testChannel.isPending ? (testChannel.variables ?? null) : null}
          deletingId={deleteChannel.isPending ? (deleteChannel.variables ?? null) : null}
          onToggleEnabled={(ch, next) =>
            updateChannel.mutate({ channelId: ch.id, body: { enabled: next } })
          }
          onTest={(ch) => testChannel.mutate(ch.id)}
          onEdit={(ch) => openModal(ch)}
          onDelete={(ch) => deleteChannel.mutate(ch.id)}
          onCreate={() => openModal(null)}
        />
      ) : (
        <DeliveryList
          channels={channels}
          deliveries={deliveries}
          loading={deliveriesQuery.isLoading}
          channelFilter={channelFilter}
          statusFilter={statusFilter}
          retryingId={retryDelivery.isPending ? (retryDelivery.variables ?? null) : null}
          onChannelFilterChange={setChannelFilter}
          onStatusFilterChange={setStatusFilter}
          onRetry={(item) => retryDelivery.mutate(item.id)}
        />
      )}

      {dialogOpen ? (
        <ChannelDialog
          key={editing?.id ?? 'new'}
          open
          editing={editing}
          pending={createChannel.isPending || updateChannel.isPending}
          errorText={formError}
          onClose={() => setDialogOpen(false)}
          onCreate={(body) => {
            setFormError('');
            createChannel.mutate(body, {
              onSuccess: () => setDialogOpen(false),
              onError: (err) => setFormError(errorMessage(err)),
            });
          }}
          onUpdate={(channelId, body) => {
            setFormError('');
            updateChannel.mutate(
              { channelId, body },
              {
                onSuccess: () => setDialogOpen(false),
                onError: (err) => setFormError(errorMessage(err)),
              },
            );
          }}
        />
      ) : null}
    </PageShell>
  );
}
