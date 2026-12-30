import type { ReactNode } from 'react';

import type { AccentTone } from '../../../core/workbench-store';
import { cn } from '../../lib/cn';

export type SemanticTone = 'neutral' | 'ok' | 'warn' | 'error' | 'accent';

export interface BadgeProps {
  tone?: SemanticTone;
  children: ReactNode;
  className?: string;
}

const BADGE_TONE_CLASSES: Record<SemanticTone, string> = {
  neutral: 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] text-[var(--sm-text-muted)]',
  ok: 'border-[var(--sm-tint-emerald-border)] bg-[var(--sm-tint-emerald-bg)] text-[var(--sm-tint-emerald-fg)]',
  warn: 'border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] text-[var(--sm-tint-amber-fg)]',
  error:
    'border-[var(--sm-tint-coral-border)] bg-[var(--sm-tint-coral-bg)] text-[var(--sm-tint-coral-fg)]',
  accent:
    'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]',
};

/** Compact semantic status badge shared across all SoloMast workbench features. */
export function Badge({ tone = 'neutral', children, className }: BadgeProps) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 whitespace-nowrap rounded-full border px-2 py-0.5 text-[11px] font-medium leading-[1.3]',
        BADGE_TONE_CLASSES[tone],
        className,
      )}
    >
      {children}
    </span>
  );
}

export interface PropPillProps {
  icon?: ReactNode;
  tone?: SemanticTone;
  mono?: boolean;
  children: ReactNode;
  className?: string;
}

/** Linear-inspired compact metadata property chip for inline telemetry and scopes. */
export function PropPill({
  icon,
  tone = 'neutral',
  mono = false,
  children,
  className,
}: PropPillProps) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 rounded-[var(--sm-radius-md)] border px-2 py-0.5 text-[11.5px] font-medium leading-[1.35]',
        BADGE_TONE_CLASSES[tone],
        mono && 'sm-mono',
        className,
      )}
    >
      {icon ? <span className="shrink-0 opacity-85">{icon}</span> : null}
      <span className="truncate">{children}</span>
    </span>
  );
}

const SQUIRCLE_TONES: Record<AccentTone, string> = {
  cyan: 'border-[var(--sm-tint-cyan-border)] bg-[var(--sm-tint-cyan-bg)] text-[var(--sm-tint-cyan-fg)]',
  indigo:
    'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]',
  amber:
    'border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] text-[var(--sm-tint-amber-fg)]',
  emerald:
    'border-[var(--sm-tint-emerald-border)] bg-[var(--sm-tint-emerald-bg)] text-[var(--sm-tint-emerald-fg)]',
  coral:
    'border-[var(--sm-tint-coral-border)] bg-[var(--sm-tint-coral-bg)] text-[var(--sm-tint-coral-fg)]',
};

export interface SquircleProps {
  tone: AccentTone;
  size?: 'sm' | 'md' | 'lg';
  children: ReactNode;
  className?: string;
}

/** Colored signal squircle emblem marking projects, agents, and host clusters. */
export function Squircle({ tone, size = 'md', children, className }: SquircleProps) {
  return (
    <span
      className={cn(
        'inline-flex shrink-0 items-center justify-center border font-semibold',
        size === 'sm' && 'h-5 w-5 rounded-[6px] text-[10px]',
        size === 'md' && 'h-7 w-7 rounded-[7px] text-[12px]',
        size === 'lg' && 'h-9 w-9 rounded-[9px] text-[14px]',
        SQUIRCLE_TONES[tone],
        className,
      )}
    >
      {children}
    </span>
  );
}

const DOT_TONES: Record<SemanticTone, string> = {
  ok: 'bg-[var(--sm-chart-emerald)]',
  warn: 'bg-[var(--sm-chart-amber)]',
  error: 'bg-[var(--sm-chart-alert)]',
  accent: 'bg-[var(--sm-chart-indigo)]',
  neutral: 'bg-[var(--sm-text-muted)]',
};

export interface StatusDotProps {
  tone: SemanticTone;
  pulse?: boolean;
  className?: string;
}

/** High-legibility 6px semantic indicator dot with optional live pulse halo. */
export function StatusDot({ tone, pulse = false, className }: StatusDotProps) {
  return (
    <span
      aria-hidden="true"
      className={cn(
        'inline-block h-[6.5px] w-[6.5px] shrink-0 rounded-full',
        DOT_TONES[tone],
        pulse && 'shadow-[0_0_0_3px_var(--sm-pulse-ring)]',
        className,
      )}
    />
  );
}

/** Compact keyboard shortcut keycap styled with recessed borders. */
export function KbdKey({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <kbd
      className={cn(
        'sm-mono inline-flex min-w-[20px] items-center justify-center rounded-[5px] border border-[var(--sm-kbd-border)] bg-[var(--sm-kbd-bg)] px-1.5 py-0.5 text-[10.5px] leading-none text-[var(--sm-text-muted)]',
        className,
      )}
    >
      {children}
    </kbd>
  );
}
