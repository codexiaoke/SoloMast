import type { FeedbackItemRecord } from '../../../../../core/platform-store';
import { MessageIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill, type SemanticTone } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';

const STATUS_META: Record<FeedbackItemRecord['status'], { label: string; tone: SemanticTone }> = {
  triage: { label: '待分诊', tone: 'warn' },
  planned: { label: '已排期', tone: 'neutral' },
  in_progress: { label: '开发中', tone: 'accent' },
  shipped: { label: '已随新版上线', tone: 'ok' },
};

export interface FeedbackListSectionProps {
  items: readonly FeedbackItemRecord[];
  onConvert: (feedbackId: string) => void;
  onMarkShipped: (feedbackId: string, trackingCode: string) => void;
}

/** Feedback card list with one-click convert-to-task and shipped version status propagation. */
export function FeedbackListSection({ items, onConvert, onMarkShipped }: FeedbackListSectionProps) {
  return (
    <div className="space-y-3">
      {items.map((item) => {
        const meta = STATUS_META[item.status];
        return (
          <SurfaceCard key={item.id} className="space-y-3">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <MessageIcon size={14} className="text-[var(--sm-tint-indigo-fg)]" />
                  <Badge tone={meta.tone}>{meta.label}</Badge>
                  <PropPill>{item.projectName}</PropPill>
                  <PropPill>{item.category}</PropPill>
                  <PropPill mono>查询码 {item.trackingCode}</PropPill>
                </div>
                <h2 className="text-[14px] font-semibold text-[var(--sm-text)]">{item.title}</h2>
              </div>

              <div className="flex shrink-0 flex-wrap items-center gap-2">
                {!item.linkedTaskId ? (
                  <Button variant="primary" size="sm" onClick={() => onConvert(item.id)}>
                    一键转为开发任务
                  </Button>
                ) : null}
                {item.status !== 'shipped' ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => onMarkShipped(item.id, item.trackingCode)}
                  >
                    标记随 v1.4.2 上线
                  </Button>
                ) : null}
              </div>
            </div>

            <p className="text-[12.5px] leading-[1.55] text-[var(--sm-text-muted)]">
              {item.detail}
            </p>

            <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-2 text-[11.5px] text-[var(--sm-text-muted)]">
              <span>
                对外进度回复：
                <strong className="font-medium text-[var(--sm-text)]">{item.publicReply}</strong>
              </span>
              <span className="sm-mono shrink-0">
                {item.reporter} · {item.createdAt}
              </span>
            </div>
          </SurfaceCard>
        );
      })}
    </div>
  );
}
