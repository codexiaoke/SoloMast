import { Badge } from './badge';

export interface PreviewDataBannerProps {
  /** Short Chinese milestone hint explaining why preview data is currently shown. */
  milestone: string;
  /** Optional concise detail sentence. */
  detail?: string;
}

/**
 * Explicit visual marker placed on views whose backend milestones (M2–M5) are not yet wired,
 * preventing operators from confusing preview fixtures with persisted PostgreSQL data.
 */
export function PreviewDataBanner({ milestone, detail }: PreviewDataBannerProps) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--sm-radius-lg)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] px-3.5 py-2 text-[12px] text-[var(--sm-tint-amber-fg)]">
      <div className="flex flex-wrap items-center gap-2">
        <Badge tone="warn">预览数据</Badge>
        <span className="font-medium">{milestone}</span>
        {detail ? <span className="opacity-90">· {detail}</span> : null}
      </div>
    </div>
  );
}
