import type { NotificationCategory, NotificationChannel } from '@solomast/api-client';

import { BellIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import {
  CATEGORY_META,
  CHANNEL_KIND_META,
  formatNotifyTime,
  NotifySwitch,
  SEVERITY_META,
} from '../../../components/notify-controls';

export interface ChannelListProps {
  channels: readonly NotificationChannel[];
  loading: boolean;
  testingId: string | null;
  deletingId: string | null;
  onToggleEnabled: (ch: NotificationChannel, next: boolean) => void;
  onTest: (ch: NotificationChannel) => void;
  onEdit: (ch: NotificationChannel) => void;
  onDelete: (ch: NotificationChannel) => void;
  onCreate: () => void;
}

/** Workspace external notification channel inventory with inline test and toggle controls. */
export function ChannelList({
  channels,
  loading,
  testingId,
  deletingId,
  onToggleEnabled,
  onTest,
  onEdit,
  onDelete,
  onCreate,
}: ChannelListProps) {
  if (loading) {
    return <ListRowsSkeleton rows={3} />;
  }

  if (channels.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center rounded-[var(--sm-radius-lg)] border border-dashed border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)]/40 px-6 py-12 text-center">
        <BellIcon size={24} className="text-[var(--sm-text-muted)] opacity-70" />
        <h3 className="mt-3 text-[14px] font-semibold text-[var(--sm-text)]">
          尚未配置外部通知渠道
        </h3>
        <p className="mt-1 max-w-md text-[12.5px] leading-[1.55] text-[var(--sm-text-muted)]">
          接入飞书机器人、通用 Webhook、Resend 或 SMTP
          邮箱后，用户反馈、告警与关键协作事件将自动通过后台队列异步推送。
        </p>
        <Button className="mt-4" onClick={onCreate}>
          新增通知渠道
        </Button>
      </div>
    );
  }

  return (
    <div className="divide-y divide-[var(--sm-hairline)] overflow-hidden rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-card)]">
      {channels.map((ch) => {
        const kindMeta = CHANNEL_KIND_META[ch.kind];
        const sevMeta = SEVERITY_META[ch.minSeverity];
        return (
          <div
            key={ch.id}
            className="flex flex-col gap-3 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between"
          >
            <div className="min-w-0 flex-1 space-y-1.5">
              <div className="flex flex-wrap items-center gap-2">
                <span className="truncate text-[13.5px] font-semibold text-[var(--sm-text)]">
                  {ch.name}
                </span>
                <Badge tone="accent">{kindMeta.shortLabel}</Badge>
                <Badge tone={sevMeta.tone}>{sevMeta.label}及以上</Badge>
                {ch.lastStatus === 'succeeded' ? (
                  <Badge tone="ok">最近投递正常</Badge>
                ) : ch.lastStatus === 'failed' ? (
                  <Badge tone="error">最近投递失败</Badge>
                ) : null}
              </div>

              <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[12px] text-[var(--sm-text-muted)]">
                <span className="sm-mono truncate">{ch.targetSummary}</span>
                <span>
                  订阅：
                  {ch.events.length === 0
                    ? '全部事件'
                    : ch.events
                        .map((ev) => CATEGORY_META[ev as NotificationCategory]?.label ?? ev)
                        .join('、')}
                </span>
                {ch.lastTestedAt ? (
                  <span>最近测试：{formatNotifyTime(ch.lastTestedAt)}</span>
                ) : null}
              </div>

              {ch.lastError ? (
                <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{ch.lastError}</p>
              ) : null}
            </div>

            <div className="flex shrink-0 flex-wrap items-center gap-2">
              <NotifySwitch
                compact
                checked={ch.enabled}
                onChange={(next) => onToggleEnabled(ch, next)}
                label={ch.enabled ? `停用 ${ch.name}` : `启用 ${ch.name}`}
              />
              <Button
                variant="secondary"
                size="sm"
                disabled={testingId === ch.id}
                onClick={() => onTest(ch)}
              >
                {testingId === ch.id ? '发送中…' : '发送测试'}
              </Button>
              <Button variant="ghost" size="sm" onClick={() => onEdit(ch)}>
                编辑
              </Button>
              <Button
                variant="danger-outline"
                size="sm"
                disabled={deletingId === ch.id}
                onClick={() => onDelete(ch)}
              >
                删除
              </Button>
            </div>
          </div>
        );
      })}
    </div>
  );
}
