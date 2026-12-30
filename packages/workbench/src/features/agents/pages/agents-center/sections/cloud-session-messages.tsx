import type { HarnessMessage } from '@solomast/api-client';

import { SparkIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';

export interface CloudSessionMessagesProps {
  compactedSummary: string;
  messages: readonly HarnessMessage[];
  sendingMessage: boolean;
  streamedText: string;
}

/** Scrollable persisted message list and live SSE streaming bubble for a Harness session. */
export function CloudSessionMessages({
  compactedSummary,
  messages,
  sendingMessage,
  streamedText,
}: CloudSessionMessagesProps) {
  return (
    <>
      {compactedSummary ? (
        <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-indigo-border)] bg-[var(--sm-bg-well)] px-3 py-2 text-[11.5px] text-[var(--sm-text-muted)]">
          <strong className="text-[var(--sm-text)]">已压缩早期上下文摘要：</strong>
          <p className="mt-1 whitespace-pre-wrap">{compactedSummary}</p>
        </div>
      ) : null}

      <div className="max-h-[380px] flex-1 space-y-2.5 overflow-y-auto pr-1">
        {messages.length === 0 ? (
          <p className="py-6 text-center text-[12px] text-[var(--sm-text-muted)]">
            发送第一条分析问题（可勾选「钉选」，压缩上下文时将原文保留）。
          </p>
        ) : (
          messages.map((msg) => (
            <div
              key={msg.id}
              className={
                msg.role === 'user'
                  ? 'rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-3'
                  : 'rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-surface)] p-3'
              }
            >
              <div className="mb-1 flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-1.5">
                  <Badge
                    tone={msg.role === 'user' ? 'accent' : msg.role === 'tool' ? 'warn' : 'ok'}
                  >
                    {msg.role === 'user'
                      ? '你'
                      : msg.role === 'tool'
                        ? `只读工具 · ${msg.toolName}`
                        : '云端 Harness'}
                  </Badge>
                  {msg.pinned ? <PropPill>已钉选</PropPill> : null}
                </div>
                <span className="sm-mono text-[10.5px] text-[var(--sm-text-muted)]">
                  #{msg.seq}
                </span>
              </div>
              <p className="whitespace-pre-wrap break-words text-[12.5px] leading-[1.55] text-[var(--sm-text)]">
                {msg.content}
              </p>
            </div>
          ))
        )}

        {sendingMessage ? (
          <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-cyan-border)] bg-[var(--sm-bg-well)] p-3">
            <div className="mb-1 flex items-center gap-1.5">
              <Badge tone="accent">
                <SparkIcon size={11} />
                云端推理中…
              </Badge>
            </div>
            <p className="whitespace-pre-wrap text-[12.5px] leading-[1.55] text-[var(--sm-text)]">
              {streamedText || '正在调用受限只读工具并生成回复…'}
            </p>
          </div>
        ) : null}
      </div>
    </>
  );
}
