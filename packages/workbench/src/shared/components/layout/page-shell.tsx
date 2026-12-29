import type { ReactNode } from 'react';

export interface PageShellProps {
  title: string;
  description?: string;
  actions?: ReactNode;
  children: ReactNode;
}

/** Standard responsive page container shared by all workbench feature pages. */
export function PageShell({ title, description, actions, children }: PageShellProps) {
  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-6 px-4 py-6 sm:px-6">
      <header className="flex flex-col gap-3 border-b border-[var(--border-subtle)] pb-4 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-xl font-semibold tracking-tight text-[var(--ink-primary)]">
            {title}
          </h1>
          {description ? (
            <p className="mt-1 text-sm text-[var(--ink-secondary)]">{description}</p>
          ) : null}
        </div>
        {actions ? <div className="flex items-center gap-2">{actions}</div> : null}
      </header>
      <main className="flex flex-col gap-6">{children}</main>
    </div>
  );
}
