import type { ReactNode } from 'react';

import { cn } from '../../lib/cn';

export interface PageShellProps {
  title: string;
  description?: string;
  eyebrow?: string;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
  maxWidthClass?: string;
}

/** Compact Linear-proportioned page container with 18px title and clean action slot. */
export function PageShell({
  title,
  description,
  actions,
  children,
  className,
  maxWidthClass = 'max-w-[1280px]',
}: PageShellProps) {
  return (
    <div
      className={cn(
        'mx-auto flex w-full flex-col gap-4 px-5 py-4 sm:px-6',
        maxWidthClass,
        className,
      )}
    >
      <header className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--sm-hairline)] pb-3">
        <div className="min-w-0">
          <h1 className="text-[18px] font-semibold text-[var(--sm-text)]">{title}</h1>
          {description ? (
            <p className="mt-0.5 text-[12.5px] text-[var(--sm-text-muted)]">{description}</p>
          ) : null}
        </div>
        {actions ? (
          <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>
        ) : null}
      </header>
      <div className="flex flex-col gap-4">{children}</div>
    </div>
  );
}

export interface SplitWorkbenchProps {
  subbar?: ReactNode;
  master: ReactNode;
  detail: ReactNode;
  className?: string;
}

/** Persistent desktop Master-Detail split workbench with independent scroll containers. */
export function SplitWorkbench({ subbar, master, detail, className }: SplitWorkbenchProps) {
  return (
    <div className={cn('flex h-full min-h-0 flex-col', className)}>
      {subbar ? (
        <div className="shrink-0 border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-stage)] px-5 py-3">
          {subbar}
        </div>
      ) : null}

      <div className="grid min-h-0 flex-1 grid-cols-1 md:grid-cols-[364px_minmax(0,1fr)]">
        <div className="flex min-h-0 flex-col overflow-y-auto border-[var(--sm-hairline)] md:border-r">
          {master}
        </div>
        <div className="hidden min-h-0 flex-col overflow-y-auto md:flex [&>*]:shrink-0">
          {detail}
        </div>
      </div>
    </div>
  );
}
