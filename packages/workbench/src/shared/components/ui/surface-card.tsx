import type { ReactNode } from 'react';

import { cn } from '../../lib/cn';

export interface SurfaceCardProps {
  children: ReactNode;
  className?: string;
  padded?: boolean;
}

/** Elevated machined-surface card container with top specular hairline rim. */
export function SurfaceCard({ children, className, padded = true }: SurfaceCardProps) {
  return (
    <section
      className={cn(
        'sm-module-surface rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline-strong)]',
        padded && 'p-4',
        className,
      )}
    >
      {children}
    </section>
  );
}

export interface SectionHeaderProps {
  title: string;
  subtitle?: string;
  badge?: ReactNode;
  action?: ReactNode;
  className?: string;
}

/** Consistent structural section title row with right-aligned contextual actions. */
export function SectionHeader({ title, subtitle, badge, action, className }: SectionHeaderProps) {
  return (
    <div className={cn('flex flex-wrap items-center justify-between gap-2', className)}>
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="text-[13.5px] font-semibold text-[var(--sm-text)]">{title}</h2>
          {badge}
        </div>
        {subtitle ? (
          <p className="mt-0.5 text-[12px] text-[var(--sm-text-muted)]">{subtitle}</p>
        ) : null}
      </div>
      {action ? <div className="flex shrink-0 items-center gap-2">{action}</div> : null}
    </div>
  );
}

export interface PropertyStripItem {
  label: string;
  value: ReactNode;
  mono?: boolean;
}

export interface PropertyStripProps {
  items: readonly PropertyStripItem[];
  className?: string;
}

/** Horizontal hairline-divided telemetry metadata strip inspired by Linear object headers. */
export function PropertyStrip({ items, className }: PropertyStripProps) {
  return (
    <dl
      className={cn(
        'grid grid-cols-2 divide-y divide-[var(--sm-hairline)] overflow-hidden rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] sm:grid-cols-3 lg:grid-cols-5 lg:divide-x lg:divide-y-0',
        className,
      )}
    >
      {items.map((item) => (
        <div key={item.label} className="min-w-0 px-3 py-2">
          <dt className="text-[11px] font-medium text-[var(--sm-text-muted)]">{item.label}</dt>
          <dd
            className={cn(
              'mt-0.5 break-words text-[12.5px] font-medium text-[var(--sm-text)]',
              item.mono && 'sm-mono',
            )}
          >
            {item.value}
          </dd>
        </div>
      ))}
    </dl>
  );
}

export interface SegmentedOption<T extends string> {
  id: T;
  label: string;
  count?: number;
}

export interface SegmentedControlProps<T extends string> {
  ariaLabel: string;
  value: T;
  options: readonly SegmentedOption<T>[];
  onChange: (next: T) => void;
  className?: string;
}

/** Compact segmented tab control preserving >= 26px vertical click target height. */
export function SegmentedControl<T extends string>({
  ariaLabel,
  value,
  options,
  onChange,
  className,
}: SegmentedControlProps<T>) {
  return (
    <div
      role="tablist"
      aria-label={ariaLabel}
      className={cn(
        'inline-flex max-w-full flex-wrap items-center gap-0.5 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] p-0.5',
        className,
      )}
    >
      {options.map((option) => {
        const selected = option.id === value;
        return (
          <button
            key={option.id}
            type="button"
            role="tab"
            aria-selected={selected}
            onClick={() => onChange(option.id)}
            className={cn(
              'sm-pressable inline-flex min-h-[26px] cursor-pointer items-center gap-1.5 whitespace-nowrap rounded-[6px] px-2.5 text-[12px] font-medium',
              selected
                ? 'bg-[var(--sm-bg-pill)] text-[var(--sm-text)] shadow-[var(--sm-rim-top)]'
                : 'text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
            )}
          >
            <span>{option.label}</span>
            {option.count !== undefined ? (
              <span className="sm-mono text-[11px] opacity-75">{option.count}</span>
            ) : null}
          </button>
        );
      })}
    </div>
  );
}

export interface EmptyStateProps {
  title: string;
  description: string;
  action?: ReactNode;
}

/** Centered empty-state well for filtered tables and master-detail detail panes. */
export function EmptyState({ title, description, action }: EmptyStateProps) {
  return (
    <div className="flex flex-col items-center justify-center rounded-[var(--sm-radius-lg)] border border-dashed border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-6 py-10 text-center">
      <p className="text-[13px] font-medium text-[var(--sm-text)]">{title}</p>
      <p className="mt-1 max-w-sm text-[12px] text-[var(--sm-text-muted)]">{description}</p>
      {action ? <div className="mt-4">{action}</div> : null}
    </div>
  );
}
