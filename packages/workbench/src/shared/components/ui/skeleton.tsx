import { cn } from '../../lib/cn';

export interface SkeletonProps {
  className?: string;
}

/** Smooth directional shimmer block matching SoloMast surface geometry. */
export function Skeleton({ className }: SkeletonProps) {
  return (
    <div
      aria-hidden="true"
      className={cn('sm-skeleton rounded-[var(--sm-radius-md)]', className)}
    />
  );
}

export interface TopProgressBarProps {
  active: boolean;
}

/** Razor-thin 2px top progress indicator rendered along the stage header during background fetches. */
export function TopProgressBar({ active }: TopProgressBarProps) {
  return (
    <div
      aria-hidden={!active}
      className={cn(
        'pointer-events-none absolute inset-x-0 top-0 z-20 transition-opacity duration-200',
        active ? 'opacity-100' : 'opacity-0',
      )}
    >
      <div className="sm-progress-track">{active ? <div className="sm-progress-bar" /> : null}</div>
    </div>
  );
}

/**
 * Full-frame console shell skeleton matching the exact 52px rail + 216px sidebar +
 * stage proportions so browser refreshes hydrate smoothly without a full-screen splash jump.
 */
const SKELETON_SLOTS = ['s1', 's2', 's3', 's4', 's5', 's6', 's7', 's8'] as const;

export function ConsoleShellSkeleton() {
  return (
    <div
      role="status"
      aria-label="正在载入工作台"
      className="grid h-dvh w-full grid-cols-1 grid-rows-[minmax(0,1fr)] overflow-hidden bg-[var(--sm-bg-shell)] md:grid-cols-[52px_minmax(0,1fr)] lg:grid-cols-[52px_216px_minmax(0,1fr)]"
    >
      <div className="hidden flex-col items-center gap-3 border-r border-[var(--sm-hairline)] bg-[var(--sm-bg-rail)] py-3 md:flex">
        <Skeleton className="h-7 w-7 rounded-[8px]" />
        <div className="mt-2 flex flex-col gap-2.5">
          <Skeleton className="h-7 w-7 rounded-[7px]" />
          <Skeleton className="h-7 w-7 rounded-[7px]" />
          <Skeleton className="h-7 w-7 rounded-[7px]" />
          <Skeleton className="h-7 w-7 rounded-[7px]" />
        </div>
      </div>

      <div className="hidden flex-col gap-4 border-r border-[var(--sm-hairline)] bg-[var(--sm-bg-sidebar)] p-3.5 lg:flex">
        <div className="flex items-center justify-between gap-2">
          <Skeleton className="h-4 w-24" />
          <Skeleton className="h-5 w-5 rounded-[5px]" />
        </div>
        <div className="space-y-2 pt-1">
          <Skeleton className="h-7 w-full" />
          <Skeleton className="h-7 w-full" />
          <Skeleton className="h-7 w-4/5" />
        </div>
        <div className="mt-2 space-y-2 border-t border-[var(--sm-hairline)] pt-4">
          <Skeleton className="h-3 w-16" />
          <Skeleton className="h-6 w-full" />
          <Skeleton className="h-6 w-5/6" />
        </div>
      </div>

      <div className="flex min-h-0 flex-col md:p-2">
        <div className="sm-stage-surface relative flex min-h-0 flex-1 flex-col overflow-hidden border-[var(--sm-stage-rim)] md:rounded-[10px] md:border">
          <TopProgressBar active />

          <div className="flex h-[var(--sm-topbar-h)] shrink-0 items-center justify-between border-b border-[var(--sm-hairline)] px-4">
            <Skeleton className="h-4 w-28" />
            <div className="flex items-center gap-2">
              <Skeleton className="h-7 w-32" />
              <Skeleton className="hidden h-7 w-20 sm:block" />
            </div>
          </div>

          <div className="mx-auto w-full max-w-[1200px] space-y-5 p-5">
            <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
              <div className="sm-module-surface space-y-3 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] p-4">
                <Skeleton className="h-4 w-32" />
                <Skeleton className="h-3 w-3/4" />
                <Skeleton className="h-24 w-full" />
              </div>
              <div className="sm-module-surface space-y-3 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] p-4">
                <Skeleton className="h-4 w-28" />
                <Skeleton className="h-3 w-2/3" />
                <Skeleton className="h-24 w-full" />
              </div>
            </div>

            <div className="sm-module-surface space-y-3 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] p-4">
              <Skeleton className="h-4 w-36" />
              <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                <Skeleton className="h-20 w-full" />
                <Skeleton className="h-20 w-full" />
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

/** Two-column card grid skeleton for Projects and Model Center loading states. */
export function CardGridSkeleton({ count = 4 }: { count?: number }) {
  return (
    <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
      {SKELETON_SLOTS.slice(0, count).map((slot) => (
        <div
          key={`card-${slot}`}
          className="sm-module-surface space-y-3 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] p-4"
        >
          <div className="flex items-start justify-between gap-3">
            <div className="flex items-center gap-2.5">
              <Skeleton className="h-8 w-8 rounded-[8px]" />
              <div className="space-y-1.5">
                <Skeleton className="h-4 w-32" />
                <Skeleton className="h-3 w-44" />
              </div>
            </div>
            <Skeleton className="h-5 w-14 rounded-full" />
          </div>
          <Skeleton className="h-3 w-full" />
          <div className="flex items-center justify-between border-t border-[var(--sm-hairline)] pt-3">
            <Skeleton className="h-3 w-24" />
            <Skeleton className="h-6 w-20" />
          </div>
        </div>
      ))}
    </div>
  );
}

/** Stacked row skeleton for Ideas, Secrets, and Cloud Sessions lists. */
export function ListRowsSkeleton({ rows = 4 }: { rows?: number }) {
  return (
    <div className="divide-y divide-[var(--sm-hairline)]">
      {SKELETON_SLOTS.slice(0, rows).map((slot) => (
        <div key={`row-${slot}`} className="flex items-center justify-between gap-3 px-3.5 py-3">
          <div className="min-w-0 flex-1 space-y-2">
            <Skeleton className="h-3.5 w-3/4" />
            <div className="flex items-center gap-2">
              <Skeleton className="h-4 w-16 rounded-full" />
              <Skeleton className="h-3 w-24" />
            </div>
          </div>
          <Skeleton className="h-6 w-12 shrink-0" />
        </div>
      ))}
    </div>
  );
}

/** Detail pane skeleton for Project Detail and Research Reports loading states. */
export function DetailPanelSkeleton() {
  return (
    <div className="space-y-4">
      <div className="sm-module-surface space-y-3 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] p-4">
        <Skeleton className="h-4 w-48" />
        <Skeleton className="h-3 w-full" />
        <Skeleton className="h-3 w-5/6" />
        <Skeleton className="h-28 w-full" />
      </div>
      <div className="sm-module-surface space-y-2.5 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] p-4">
        <Skeleton className="h-4 w-32" />
        <Skeleton className="h-3 w-2/3" />
        <Skeleton className="h-3 w-1/2" />
      </div>
    </div>
  );
}
