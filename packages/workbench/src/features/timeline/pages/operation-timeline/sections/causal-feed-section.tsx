import { useState } from 'react';

import type { TimelineEventRecord } from '../../../../../core/workbench-store';
import { type SemanticTone, StatusDot } from '../../../../../shared/components/ui/badge';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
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
}

/** High-scan date-grouped activity log with progressive disclosure for technical metadata. */
export function CausalFeedSection({ events, focusEventId, onClearFocus }: CausalFeedSectionProps) {
  const [expandedId, setExpandedId] = useState<string | null>(null);

  if (events.length === 0) {
    return (
      <EmptyState title="暂无匹配记录" description="尝试清除日期筛选或换一个关键词查看全部记录。" />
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
        <section key={dateGroup} className="space-y-2">
          <div className="flex items-center gap-2.5">
            <h2 className="sm-mono text-[11.5px] font-medium text-[var(--sm-text-muted)]">
              {dateGroup}
            </h2>
            <div className="h-px flex-1 bg-[var(--sm-hairline)]" />
          </div>

          <div className="divide-y divide-[var(--sm-hairline)] rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-elevated)]">
            {items.map((event) => {
              const isFocused = event.id === focusEventId;
              const isExpanded = expandedId === event.id;
              return (
                <div
                  key={event.id}
                  className={cn(
                    'px-4 py-2.5 transition-colors',
                    isFocused && 'bg-[var(--sm-tint-indigo-bg)]',
                  )}
                >
                  <div className="flex items-center justify-between gap-3">
                    <div className="flex min-w-0 items-center gap-2.5">
                      <StatusDot tone={RESULT_TONES[event.result]} />
                      <span className="truncate text-[13px] text-[var(--sm-text)]">
                        {event.title}
                      </span>
                    </div>

                    <div className="flex shrink-0 items-center gap-3 text-[11.5px] text-[var(--sm-text-muted)]">
                      <span className="hidden sm:inline">{event.resultLabel}</span>
                      <span className="sm-mono">{event.time}</span>
                      {isFocused ? (
                        <button
                          type="button"
                          onClick={onClearFocus}
                          className="cursor-pointer text-[var(--sm-tint-indigo-fg)] hover:underline"
                        >
                          取消高亮
                        </button>
                      ) : null}
                      <button
                        type="button"
                        aria-expanded={isExpanded}
                        onClick={() => setExpandedId(isExpanded ? null : event.id)}
                        className="cursor-pointer text-[11.5px] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]"
                      >
                        {isExpanded ? '收起' : '详情'}
                      </button>
                    </div>
                  </div>

                  {isExpanded ? (
                    <div className="sm-mono mt-2 break-all rounded-[6px] bg-[var(--sm-bg-well)] px-3 py-2 text-[11px] leading-[1.55] text-[var(--sm-text-muted)]">
                      {event.redactedPayload}
                    </div>
                  ) : null}
                </div>
              );
            })}
          </div>
        </section>
      ))}
    </div>
  );
}
