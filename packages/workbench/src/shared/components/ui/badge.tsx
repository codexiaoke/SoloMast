import type { ReactNode } from 'react';

import { cn } from '../../lib/cn';

export interface BadgeProps {
  tone?: 'neutral' | 'ok' | 'warn' | 'error';
  children: ReactNode;
  className?: string;
}

/** Compact semantic status badge shared across workbench features. */
export function Badge({ tone = 'neutral', children, className }: BadgeProps) {
  return (
    <span
      className={cn(
        'inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium',
        tone === 'neutral' && 'bg-[var(--surface-muted)] text-[var(--ink-secondary)]',
        tone === 'ok' && 'bg-[var(--surface-muted)] text-[var(--status-ok)]',
        tone === 'warn' && 'bg-[var(--surface-muted)] text-[var(--status-warn)]',
        tone === 'error' && 'bg-[var(--surface-muted)] text-[var(--status-error)]',
        className,
      )}
    >
      {children}
    </span>
  );
}
