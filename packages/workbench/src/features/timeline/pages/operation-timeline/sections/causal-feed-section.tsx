import type { TimelineEventRecord } from '../../../../../core/workbench-store';
import { ChevronIcon } from '../../../../../shared/components/icons/glyphs';
import {
  Badge,
  PropPill,
  type SemanticTone,
  StatusDot,
} from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { cn } from '../../../../../shared/lib/cn';

const RESULT_TONES: Record<TimelineEventRecord['result'], SemanticTone> = {
  ok: 'ok',
  warn: 'warn',
  pending: 'accent',
  danger: 'error',
};

export interface CausalFeedSectionProps {
  events: readonly TimelineEventRecord[];
  focusEventId: string | null;
  onClearFocus: () => void;
  onRetryNotification: (eventId: string, stepName: string) => void;
}

/** Date-grouped causal audit feed displaying redacted payloads and horizontal step chains. */
export function CausalFeedSection({
  events,
  focusEventId,
  onClearFocus,
  onRetryNotification,
}: CausalFeedSectionProps) {
  if (events.length === 0) {
    return (
      <EmptyState
        title="当前筛选条件下暂无审计记录"
        description="尝试切换日期柱或清空关键词以查看完整操作时间线。"
      />
    );
  }

  const groups = new Map<string, TimelineEventRecord[]>();
  for (const event of events) {
    const bucket = groups.get(event.dateGroup) ?? [];
    bucket.push(event);
    groups.set(event.dateGroup, bucket);
  }

  return (
    <div className="space-y-5">
      {Array.from(groups.entries()).map(([dateGroup, items]) => (
        <div key={dateGroup} className="space-y-3">
          <div className="flex items-center gap-2">
            <h2 className="text-[12px] font-semibold text-[var(--sm-text-muted)]">{dateGroup}</h2>
            <div className="h-px flex-1 bg-[var(--sm-hairline)]" />
          </div>

          <div className="space-y-3">
            {items.map((event) => {
              const isFocused = event.id === focusEventId;
              return (
                <SurfaceCard
                  key={event.id}
                  className={cn(
                    'space-y-3 transition-colors',
                    isFocused &&
                      'border-[var(--sm-tint-indigo-border)] ring-1 ring-[var(--sm-tint-indigo-border)]',
                  )}
                >
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div className="min-w-0 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <Badge tone={RESULT_TONES[event.result]}>{event.resultLabel}</Badge>
                        <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">
                          {event.time} · {event.opId}
                        </span>
                        {isFocused ? (
                          <button
                            type="button"
                            onClick={onClearFocus}
                            className="cursor-pointer rounded bg-[var(--sm-tint-indigo-bg)] px-1.5 py-0.5 text-[10.5px] font-medium text-[var(--sm-tint-indigo-fg)]"
                          >
                            已从异常图定位 · 取消高亮
                          </button>
                        ) : null}
                      </div>
                      <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">
                        {event.title}
                      </h3>
                    </div>

                    <div className="flex flex-wrap items-center gap-1.5">
                      <PropPill>{event.projectName}</PropPill>
                      <PropPill>{event.actor}</PropPill>
                      <PropPill mono>{event.device}</PropPill>
                    </div>
                  </div>

                  <div className="flex flex-wrap items-stretch gap-2">
                    {event.chain.map((node, index) => (
                      <div key={node.step} className="flex items-center gap-2">
                        <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-2.5 py-2">
                          <div className="flex items-center gap-1.5 text-[11.5px] font-semibold text-[var(--sm-text)]">
                            <StatusDot
                              tone={
                                node.status === 'ok'
                                  ? 'ok'
                                  : node.status === 'warn'
                                    ? 'warn'
                                    : 'error'
                              }
                            />
                            <span>{node.step}</span>
                            <span className="sm-mono text-[10.5px] font-normal text-[var(--sm-text-muted)]">
                              {node.time}
                            </span>
                          </div>
                          <p className="mt-0.5 max-w-[260px] text-[11px] leading-[1.45] text-[var(--sm-text-muted)]">
                            {node.detail}
                          </p>
                          {node.retryable ? (
                            <div className="mt-1.5">
                              <Button
                                variant="secondary"
                                size="sm"
                                onClick={() => onRetryNotification(event.id, node.step)}
                              >
                                仅重试通知节点
                              </Button>
                            </div>
                          ) : null}
                        </div>
                        {index < event.chain.length - 1 ? (
                          <ChevronIcon
                            direction="right"
                            size={12}
                            className="hidden shrink-0 text-[var(--sm-text-muted)] sm:inline"
                          />
                        ) : null}
                      </div>
                    ))}
                  </div>

                  <div className="sm-mono break-all rounded-[6px] border border-[var(--sm-hairline)] bg-[var(--sm-bg-code)] px-2.5 py-1.5 text-[11px] text-[var(--sm-text-muted)]">
                    {event.redactedPayload}
                  </div>
                </SurfaceCard>
              );
            })}
          </div>
        </div>
      ))}
    </div>
  );
}
