import type {
  NotificationChannel,
  NotificationDelivery,
  NotificationDeliveryStatus,
} from '@solomast/api-client';

import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import {
  CHANNEL_KIND_META,
  DELIVERY_STATUS_META,
  formatNotifyTime,
} from '../../../components/notify-controls';

export interface DeliveryListProps {
  channels: readonly NotificationChannel[];
  deliveries: readonly NotificationDelivery[];
  loading: boolean;
  channelFilter: string;
  statusFilter: string;
  retryingId: string | null;
  onChannelFilterChange: (value: string) => void;
  onStatusFilterChange: (value: string) => void;
  onRetry: (delivery: NotificationDelivery) => void;
}

const STATUS_FILTER_OPTIONS = [
  { id: '', label: '全部状态' },
  { id: 'succeeded', label: '已送达' },
  { id: 'failed', label: '投递失败' },
  { id: 'queued', label: '队列中' },
];

/** Filterable external delivery log table with one-click retry for failed attempts. */
export function DeliveryList({
  channels,
  deliveries,
  loading,
  channelFilter,
  statusFilter,
  retryingId,
  onChannelFilterChange,
  onStatusFilterChange,
  onRetry,
}: DeliveryListProps) {
  const channelOptions = [
    { id: '', label: '全部渠道' },
    ...channels.map((ch) => ({ id: ch.id, label: ch.name })),
  ];

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <PopoverSelect
          ariaLabel="按渠道筛选投递记录"
          prefixLabel="渠道"
          compact
          value={channelFilter}
          options={channelOptions}
          onChange={onChannelFilterChange}
        />
        <PopoverSelect
          ariaLabel="按状态筛选投递记录"
          prefixLabel="状态"
          compact
          value={statusFilter}
          options={STATUS_FILTER_OPTIONS}
          onChange={(v) => onStatusFilterChange(v as NotificationDeliveryStatus | '')}
        />
      </div>

      {loading ? (
        <ListRowsSkeleton rows={4} />
      ) : deliveries.length === 0 ? (
        <div className="rounded-[var(--sm-radius-lg)] border border-dashed border-[var(--sm-hairline-strong)] px-6 py-10 text-center text-[12.5px] text-[var(--sm-text-muted)]">
          暂无匹配的外部投递记录。点击渠道上的「发送测试」即可立即验证连通性。
        </div>
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)] overflow-hidden rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-card)]">
          {deliveries.map((item) => {
            const st = DELIVERY_STATUS_META[item.status];
            const kindMeta = CHANNEL_KIND_META[item.channelKind];
            return (
              <div
                key={item.id}
                className="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:justify-between"
              >
                <div className="min-w-0 flex-1 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge tone={st.tone}>{st.label}</Badge>
                    <span className="truncate text-[13px] font-medium text-[var(--sm-text)]">
                      {item.title}
                    </span>
                  </div>
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[11.5px] text-[var(--sm-text-muted)]">
                    <span>
                      {item.channelName} ({kindMeta.shortLabel})
                    </span>
                    <span className="sm-mono">{item.eventType}</span>
                    {item.httpStatus > 0 ? (
                      <span className="sm-mono">HTTP {item.httpStatus}</span>
                    ) : null}
                    <span>尝试 {item.attemptCount} 次</span>
                    <span>{formatNotifyTime(item.deliveredAt ?? item.createdAt)}</span>
                  </div>
                  {item.errorMessage ? (
                    <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">
                      {item.errorMessage}
                    </p>
                  ) : null}
                </div>

                {item.status === 'failed' ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={retryingId === item.id}
                    onClick={() => onRetry(item)}
                  >
                    {retryingId === item.id ? '入队中…' : '重试投递'}
                  </Button>
                ) : null}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
