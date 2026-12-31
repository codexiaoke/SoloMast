import type { NotificationCategory, NotificationMessage } from '@solomast/api-client';
import { useState } from 'react';

import { BellIcon, SlidersIcon } from '../../../shared/components/icons/glyphs';
import { Badge } from '../../../shared/components/ui/badge';
import { Button } from '../../../shared/components/ui/button';
import { Drawer } from '../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../shared/components/ui/popover-select';
import { ListRowsSkeleton } from '../../../shared/components/ui/skeleton';
import { cn } from '../../../shared/lib/cn';
import {
  useAcknowledgeNotification,
  useMarkAllNotificationsRead,
  useMarkNotificationRead,
  useNotificationInbox,
  useNotificationUnreadCount,
} from '../api/use-notifications';
import {
  CATEGORY_META,
  EVENT_CATEGORY_OPTIONS,
  formatNotifyTime,
  SEVERITY_META,
} from './notify-controls';

export interface NotificationBellProps {
  workspaceId: string;
  onNavigate: (to: string) => void;
}

const CATEGORY_FILTER_OPTIONS = [
  { id: '', label: '全部分类' },
  ...EVENT_CATEGORY_OPTIONS.map((item) => ({ id: item.value as string, label: item.label })),
];

/** Topbar notification bell trigger and unified cross-workspace message center drawer. */
export function NotificationBell({ workspaceId, onNavigate }: NotificationBellProps) {
  const [open, setOpen] = useState(false);
  const [unreadOnly, setUnreadOnly] = useState(false);
  const [category, setCategory] = useState<string>('');

  const badgeQuery = useNotificationUnreadCount(workspaceId);
  const inboxQuery = useNotificationInbox(
    workspaceId,
    {
      unreadOnly,
      category: (category || undefined) as NotificationCategory | undefined,
      limit: 40,
    },
    open,
  );
  const markRead = useMarkNotificationRead(workspaceId);
  const acknowledge = useAcknowledgeNotification(workspaceId);
  const markAll = useMarkAllNotificationsRead(workspaceId);

  const unreadCount = inboxQuery.data?.unreadCount ?? badgeQuery.data?.unreadCount ?? 0;
  const items = inboxQuery.data?.items ?? [];

  const handleOpenItem = (msg: NotificationMessage) => {
    if (!msg.readAt) {
      markRead.mutate(msg.id);
    }
    if (msg.linkPath) {
      setOpen(false);
      onNavigate(msg.linkPath);
    }
  };

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        aria-label={unreadCount > 0 ? `统一消息中心（${unreadCount} 条未读）` : '统一消息中心'}
        title="统一消息中心"
        className={cn(
          'sm-pressable relative inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-[var(--sm-radius-md)] border border-transparent text-[var(--sm-text-muted)] transition-colors hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
          open &&
            'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-selected)] text-[var(--sm-text)]',
        )}
      >
        <BellIcon size={15} />
        {unreadCount > 0 ? (
          <span className="absolute -right-0.5 -top-0.5 inline-flex h-4 min-w-4 items-center justify-center rounded-full bg-[var(--sm-tint-coral-fg)] px-1 text-[10px] font-semibold leading-none text-white">
            {unreadCount > 99 ? '99+' : unreadCount}
          </span>
        ) : null}
      </button>

      <Drawer
        open={open}
        onClose={() => setOpen(false)}
        title="统一消息中心"
        subtitle={
          unreadCount > 0
            ? `跨工作空间聚合 · ${unreadCount} 条未读消息`
            : '跨工作空间聚合 · 全部消息已读'
        }
        footer={
          <>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setOpen(false);
                onNavigate('/settings?tab=notifications');
              }}
            >
              <SlidersIcon size={13} />
              配置通知渠道
            </Button>
            <Button
              variant="secondary"
              size="sm"
              disabled={unreadCount === 0 || markAll.isPending}
              onClick={() => markAll.mutate(undefined)}
            >
              全部标为已读
            </Button>
          </>
        }
      >
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--sm-hairline)] pb-3">
          <div className="inline-flex rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-0.5">
            <button
              type="button"
              onClick={() => setUnreadOnly(false)}
              className={cn(
                'cursor-pointer rounded-[var(--sm-radius-sm)] px-2.5 py-1 text-[12px] font-medium transition-colors',
                !unreadOnly
                  ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                  : 'text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
              )}
            >
              全部
            </button>
            <button
              type="button"
              onClick={() => setUnreadOnly(true)}
              className={cn(
                'cursor-pointer rounded-[var(--sm-radius-sm)] px-2.5 py-1 text-[12px] font-medium transition-colors',
                unreadOnly
                  ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                  : 'text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
              )}
            >
              未读{unreadCount > 0 ? ` (${unreadCount})` : ''}
            </button>
          </div>

          <PopoverSelect
            ariaLabel="按通知分类筛选"
            compact
            align="right"
            value={category}
            options={CATEGORY_FILTER_OPTIONS}
            onChange={setCategory}
          />
        </div>

        {inboxQuery.isLoading ? (
          <ListRowsSkeleton rows={5} />
        ) : items.length === 0 ? (
          <div className="flex flex-col items-center justify-center rounded-[var(--sm-radius-lg)] border border-dashed border-[var(--sm-hairline-strong)] px-6 py-12 text-center">
            <BellIcon size={22} className="text-[var(--sm-text-muted)] opacity-60" />
            <p className="mt-2.5 text-[13px] font-medium text-[var(--sm-text)]">
              {unreadOnly ? '暂无未读消息' : '消息中心很安静'}
            </p>
            <p className="mt-1 text-[12px] text-[var(--sm-text-muted)]">
              用户反馈提交、系统告警与关键协作事件都会自动汇聚到这里。
            </p>
          </div>
        ) : (
          <div className="flex flex-col gap-2.5">
            {items.map((msg) => {
              const cat = CATEGORY_META[msg.category];
              const sev = SEVERITY_META[msg.severity];
              const isUnread = !msg.readAt;
              return (
                <article
                  key={msg.id}
                  className={cn(
                    'rounded-[var(--sm-radius-lg)] border p-3 transition-colors',
                    isUnread
                      ? 'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-bg-card)]'
                      : 'border-[var(--sm-hairline)] bg-[var(--sm-bg-well)]/60',
                  )}
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                      {isUnread ? (
                        <span
                          aria-hidden="true"
                          title="未读"
                          className="size-1.5 shrink-0 rounded-full bg-[var(--sm-tint-indigo-fg)]"
                        />
                      ) : null}
                      <Badge tone={cat.tone}>{cat.label}</Badge>
                      {msg.severity !== 'info' ? <Badge tone={sev.tone}>{sev.label}</Badge> : null}
                      <span className="truncate text-[11px] text-[var(--sm-text-muted)]">
                        {msg.workspaceName}
                      </span>
                    </div>
                    <span className="shrink-0 text-[11px] text-[var(--sm-text-muted)]">
                      {formatNotifyTime(msg.createdAt)}
                    </span>
                  </div>

                  <h3 className="mt-2 text-[13px] font-semibold leading-[1.4] text-[var(--sm-text)]">
                    {msg.title}
                  </h3>
                  {msg.body ? (
                    <p className="mt-1 line-clamp-2 text-[12px] leading-[1.5] text-[var(--sm-text-muted)]">
                      {msg.body}
                    </p>
                  ) : null}

                  <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-1.5">
                      {msg.linkPath ? (
                        <Button variant="secondary" size="sm" onClick={() => handleOpenItem(msg)}>
                          查看详情
                        </Button>
                      ) : null}
                      {!msg.acknowledgedAt ? (
                        <Button
                          variant="ghost"
                          size="sm"
                          disabled={acknowledge.isPending}
                          onClick={() => acknowledge.mutate(msg.id)}
                        >
                          确认收到
                        </Button>
                      ) : (
                        <span className="text-[11px] text-[var(--sm-tint-emerald-fg)]">已确认</span>
                      )}
                    </div>
                    {isUnread ? (
                      <Button
                        variant="ghost"
                        size="sm"
                        disabled={markRead.isPending}
                        onClick={() => markRead.mutate(msg.id)}
                      >
                        标为已读
                      </Button>
                    ) : null}
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </Drawer>
    </>
  );
}
