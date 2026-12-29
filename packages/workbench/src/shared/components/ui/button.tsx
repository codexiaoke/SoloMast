import type { ButtonHTMLAttributes } from 'react';

import { cn } from '../../lib/cn';

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: 'primary' | 'secondary' | 'ghost';
}

/** Semantic button primitive styled via theme tokens. */
export function Button({ variant = 'primary', className, type = 'button', ...props }: ButtonProps) {
  return (
    <button
      type={type}
      className={cn(
        'inline-flex items-center justify-center rounded-md px-3.5 py-2 text-sm font-medium transition-opacity disabled:cursor-not-allowed disabled:opacity-50',
        variant === 'primary' &&
          'bg-[var(--accent-primary)] text-[var(--accent-fg)] hover:opacity-90',
        variant === 'secondary' &&
          'border border-[var(--border-subtle)] bg-[var(--surface-panel)] text-[var(--ink-primary)] hover:bg-[var(--surface-muted)]',
        variant === 'ghost' && 'text-[var(--ink-secondary)] hover:bg-[var(--surface-muted)]',
        className,
      )}
      {...props}
    />
  );
}
