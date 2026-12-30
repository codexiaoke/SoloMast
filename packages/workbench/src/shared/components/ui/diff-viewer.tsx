import type { ReactNode } from 'react';

import type { DiffLine } from '../../../core/workbench-store';
import { cn } from '../../lib/cn';

const DIFF_LINE_CLASSES: Record<DiffLine['kind'], string> = {
  ctx: 'text-[var(--sm-text-muted)]',
  add: 'bg-[var(--sm-diff-add-bg)] text-[var(--sm-diff-add-fg)]',
  del: 'bg-[var(--sm-diff-del-bg)] text-[var(--sm-diff-del-fg)]',
  mod: 'bg-[var(--sm-diff-mod-bg)] text-[var(--sm-diff-mod-fg)]',
};

export interface DiffViewerProps {
  title?: string;
  meta?: string;
  lines: readonly DiffLine[];
  className?: string;
}

/** Monospace unified preflight diff viewer with safe wrapping to avoid horizontal clipping. */
export function DiffViewer({ title, meta, lines, className }: DiffViewerProps) {
  const seenCounts = new Map<string, number>();
  const keyedLines = lines.map((line) => {
    const signature = `${line.kind}:${line.text}`;
    const nextCount = (seenCounts.get(signature) ?? 0) + 1;
    seenCounts.set(signature, nextCount);
    return { key: `${signature}#${nextCount}`, line };
  });

  return (
    <div
      className={cn(
        'overflow-hidden rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-code)]',
        className,
      )}
    >
      {title || meta ? (
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-1.5">
          <span className="text-[11.5px] font-medium text-[var(--sm-text)]">{title}</span>
          {meta ? (
            <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">{meta}</span>
          ) : null}
        </div>
      ) : null}
      <div className="py-1.5">
        {keyedLines.map(({ key, line }) => (
          <div
            key={key}
            className={cn(
              'sm-mono whitespace-pre-wrap break-all px-3 py-0.5 text-[11.5px] leading-[1.55]',
              DIFF_LINE_CLASSES[line.kind],
            )}
          >
            {line.text}
          </div>
        ))}
      </div>
    </div>
  );
}

export interface CompareWellSide {
  eyebrow: string;
  badge?: ReactNode;
  lines: readonly string[];
  tone?: 'before' | 'after';
}

export interface CompareWellsProps {
  before: CompareWellSide;
  after: CompareWellSide;
  className?: string;
}

/** Side-by-side Before/After comparison wells for high-stakes release approval inspection. */
export function CompareWells({ before, after, className }: CompareWellsProps) {
  return (
    <div className={cn('grid grid-cols-1 gap-2.5 md:grid-cols-2', className)}>
      {[
        { side: before, fallbackTone: 'before' as const },
        { side: after, fallbackTone: 'after' as const },
      ].map(({ side, fallbackTone }) => {
        const tone = side.tone ?? fallbackTone;
        return (
          <div
            key={side.eyebrow}
            className={cn(
              'rounded-[var(--sm-radius-lg)] border p-3',
              tone === 'after'
                ? 'border-[var(--sm-tint-emerald-border)] bg-[var(--sm-bg-well)]'
                : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)]',
            )}
          >
            <div className="mb-2 flex items-center justify-between gap-2">
              <span className="text-[11px] font-semibold uppercase tracking-[0.04em] text-[var(--sm-text-muted)]">
                {side.eyebrow}
              </span>
              {side.badge}
            </div>
            <ul className="space-y-1">
              {side.lines.map((item) => (
                <li
                  key={item}
                  className={cn(
                    'sm-mono whitespace-pre-wrap break-all rounded-[4px] px-2 py-0.5 text-[11.5px] leading-[1.5]',
                    tone === 'after'
                      ? 'bg-[var(--sm-diff-add-bg)] text-[var(--sm-diff-add-fg)]'
                      : 'text-[var(--sm-text-muted)]',
                  )}
                >
                  {item}
                </li>
              ))}
            </ul>
          </div>
        );
      })}
    </div>
  );
}
