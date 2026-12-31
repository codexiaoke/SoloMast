import type { FeedbackStatus, PublicFeedbackItem } from '@solomast/api-client';
import { useState } from 'react';
import { Badge } from '../../../../../shared/components/ui/badge';
import { cn } from '../../../../../shared/lib/cn';
import { useUpvotePublicFeedback } from '../../../api/use-feedback';
import {
  CATEGORY_LABELS,
  CATEGORY_TONES,
  formatRelativeTime,
  STATUS_LABELS,
  STATUS_TONES,
} from '../../../components/feedback-meta';

interface Props {
  slug: string;
  items: PublicFeedbackItem[];
}

type BoardFilter = 'all' | 'planned' | 'in_progress' | 'shipped';

const BOARD_FILTERS: ReadonlyArray<{ id: BoardFilter; label: string }> = [
  { id: 'all', label: '全部' },
  { id: 'planned', label: '已规划' },
  { id: 'in_progress', label: '开发中' },
  { id: 'shipped', label: '已上线' },
];

export function PublicFeedbackBoard({ slug, items }: Props) {
  const [filter, setFilter] = useState<BoardFilter>('all');
  const [votedIds, setVotedIds] = useState<Record<string, boolean>>({});
  const upvote = useUpvotePublicFeedback(slug);

  const filtered = items.filter((item) => {
    if (filter === 'all') return true;
    return item.status === (filter as FeedbackStatus);
  });

  function handleVote(id: string) {
    upvote.mutate(id, {
      onSuccess: (res) => {
        setVotedIds((prev) => ({ ...prev, [id]: res.upvoted }));
      },
    });
  }

  return (
    <div className="space-y-3">
      <div
        className="flex flex-wrap items-center gap-1"
        role="tablist"
        aria-label="按状态筛选路线图"
      >
        {BOARD_FILTERS.map((opt) => {
          const active = opt.id === filter;
          const count =
            opt.id === 'all' ? items.length : items.filter((i) => i.status === opt.id).length;
          return (
            <button
              key={opt.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => setFilter(opt.id)}
              className={cn(
                'inline-flex min-h-[28px] cursor-pointer items-center gap-1.5 rounded-[var(--sm-radius-md)] px-2.5 text-[12px] font-medium transition-colors',
                active
                  ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                  : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
              )}
            >
              <span>{opt.label}</span>
              <span className="sm-mono text-[11px] opacity-70">{count}</span>
            </button>
          );
        })}
      </div>

      {filtered.length === 0 ? (
        <div className="rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] px-6 py-12 text-center text-[13px] text-[var(--sm-text-muted)]">
          暂无公开展示的建议或版本动态，欢迎切换到「提交反馈」提出你的想法。
        </div>
      ) : (
        <div className="overflow-hidden rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] shadow-[var(--sm-rim-top)]">
          <ul className="divide-y divide-[var(--sm-hairline)]">
            {filtered.map((item) => {
              const voted = Boolean(votedIds[item.id]);
              return (
                <li key={item.id} className="flex items-start gap-3.5 px-4 py-4">
                  <button
                    type="button"
                    aria-pressed={voted}
                    disabled={upvote.isPending}
                    onClick={() => handleVote(item.id)}
                    className={cn(
                      'flex min-h-[46px] min-w-[46px] shrink-0 cursor-pointer flex-col items-center justify-center rounded-[var(--sm-radius-lg)] border text-[12px] font-semibold transition-colors',
                      voted
                        ? 'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]'
                        : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]',
                    )}
                  >
                    <span aria-hidden="true" className="text-[10px] leading-none">
                      ▲
                    </span>
                    <span className="sm-mono mt-0.5">{item.upvoteCount}</span>
                  </button>

                  <div className="min-w-0 flex-1 space-y-1.5">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <Badge tone={CATEGORY_TONES[item.category]}>
                        {CATEGORY_LABELS[item.category]}
                      </Badge>
                      <Badge tone={STATUS_TONES[item.status]}>{STATUS_LABELS[item.status]}</Badge>
                      {item.shippedVersion ? (
                        <Badge tone="ok">已随 {item.shippedVersion} 上线</Badge>
                      ) : null}
                      <span className="sm-mono ml-auto text-[11.5px] text-[var(--sm-text-muted)]">
                        {item.trackingCode} · {formatRelativeTime(item.createdAt)}
                      </span>
                    </div>

                    <h3 className="text-[14px] font-semibold text-[var(--sm-text)]">
                      {item.title}
                    </h3>
                    {item.detail ? (
                      <p className="whitespace-pre-wrap text-[12.5px] leading-relaxed text-[var(--sm-text-muted)]">
                        {item.detail}
                      </p>
                    ) : null}
                    {item.publicReply ? (
                      <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12px] text-[var(--sm-text)]">
                        <span className="font-medium text-[var(--sm-tint-indigo-fg)]">
                          开发者回复：
                        </span>
                        <span className="whitespace-pre-wrap">{item.publicReply}</span>
                      </div>
                    ) : null}
                  </div>
                </li>
              );
            })}
          </ul>
        </div>
      )}
    </div>
  );
}
