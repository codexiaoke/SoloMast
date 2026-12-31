import type { ErrorEvent } from '@solomast/api-client';
import { useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { useToastStore } from '../../../../../shared/hooks/use-toast';

export interface EventInspectorProps {
  events: readonly ErrorEvent[];
}

/** Sanitized stack trace, tags, and runtime context inspector across recent error occurrences. */
export function EventInspector({ events }: EventInspectorProps) {
  const toast = useToastStore((s) => s.show);
  const [eventIdx, setEventIdx] = useState(0);

  const activeEvent = events[eventIdx] ?? events[0];
  if (!activeEvent) return null;

  const tagEntries = Object.entries(activeEvent.tags ?? {});
  const ctxEntries = Object.entries(activeEvent.context ?? {});

  const copyStack = async () => {
    if (!activeEvent.stackTrace) return;
    try {
      await navigator.clipboard.writeText(activeEvent.stackTrace);
      toast('已复制脱敏堆栈');
    } catch {
      toast('复制失败，请手动选中复制');
    }
  };

  return (
    <section className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-[13px] font-semibold text-[var(--sm-text)]">
          脱敏堆栈与发生现场（最近 {events.length} 次）
        </h3>
        <div className="flex items-center gap-1.5">
          {events.length > 1 ? (
            <>
              <Button
                variant="ghost"
                size="sm"
                disabled={eventIdx <= 0}
                onClick={() => setEventIdx((n) => Math.max(0, n - 1))}
              >
                较新
              </Button>
              <span className="sm-mono text-[11.5px] text-[var(--sm-text-muted)]">
                {eventIdx + 1} / {events.length}
              </span>
              <Button
                variant="ghost"
                size="sm"
                disabled={eventIdx >= events.length - 1}
                onClick={() => setEventIdx((n) => Math.min(events.length - 1, n + 1))}
              >
                较早
              </Button>
            </>
          ) : null}
          {activeEvent.stackTrace ? (
            <Button variant="secondary" size="sm" onClick={() => void copyStack()}>
              复制堆栈
            </Button>
          ) : null}
        </div>
      </div>

      <div className="rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3.5">
        <div className="mb-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11.5px] text-[var(--sm-text-muted)]">
          <span className="sm-mono">{activeEvent.exceptionType}</span>
          <span>版本：{activeEvent.releaseVersion || '未标注'}</span>
          {activeEvent.channel ? <span>渠道：{activeEvent.channel}</span> : null}
          <span>时间：{new Date(activeEvent.occurredAt).toLocaleString('zh-CN')}</span>
        </div>
        <p className="text-[12.5px] leading-[1.5] text-[var(--sm-text)]">{activeEvent.message}</p>
        {activeEvent.stackTrace ? (
          <pre className="sm-mono mt-3 max-h-[260px] overflow-auto rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-shell)] p-3 text-[11.5px] leading-[1.6] text-[var(--sm-text)]">
            {activeEvent.stackTrace}
          </pre>
        ) : null}
      </div>

      {tagEntries.length > 0 || ctxEntries.length > 0 ? (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {tagEntries.length > 0 ? (
            <div className="rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-card)] p-3">
              <div className="mb-2 text-[11.5px] font-semibold text-[var(--sm-text-muted)]">
                标签（服务端已脱敏）
              </div>
              <div className="flex flex-wrap gap-1.5">
                {tagEntries.map(([k, v]) => (
                  <span
                    key={k}
                    className="sm-mono rounded border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2 py-0.5 text-[11px] text-[var(--sm-text)]"
                  >
                    {k}: {v}
                  </span>
                ))}
              </div>
            </div>
          ) : null}
          {ctxEntries.length > 0 ? (
            <div className="rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-card)] p-3">
              <div className="mb-2 text-[11.5px] font-semibold text-[var(--sm-text-muted)]">
                上下文信息
              </div>
              <dl className="space-y-1 text-[11.5px]">
                {ctxEntries.map(([k, v]) => (
                  <div key={k} className="flex justify-between gap-3">
                    <dt className="sm-mono text-[var(--sm-text-muted)]">{k}</dt>
                    <dd className="sm-mono truncate text-[var(--sm-text)]">
                      {typeof v === 'string' ? v : JSON.stringify(v)}
                    </dd>
                  </div>
                ))}
              </dl>
            </div>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
