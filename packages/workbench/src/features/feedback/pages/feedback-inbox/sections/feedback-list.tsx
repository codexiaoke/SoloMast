import type { FeedbackItem } from '@solomast/api-client';
import { Badge } from '../../../../../shared/components/ui/badge';
import {
  CATEGORY_LABELS,
  CATEGORY_TONES,
  formatRelativeTime,
  STATUS_LABELS,
  STATUS_TONES,
} from '../../../components/feedback-meta';

interface Props {
  items: FeedbackItem[];
  selectedId?: string;
  onSelect: (id: string) => void;
}

export function FeedbackList({ items, selectedId, onSelect }: Props) {
  return (
    <div className="overflow-hidden rounded-[var(--sm-radius-xl)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] shadow-[var(--sm-rim-top)]">
      <ul className="divide-y divide-[var(--sm-hairline)]">
        {items.map((item) => {
          const active = selectedId === item.id;
          return (
            <li key={item.id}>
              <button
                type="button"
                onClick={() => onSelect(item.id)}
                className={`block w-full cursor-pointer px-4 py-3 text-left transition-colors hover:bg-[var(--sm-bg-hover)] ${
                  active ? 'bg-[var(--sm-bg-selected)]' : ''
                }`}
              >
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="sm-mono text-[11.5px] text-[var(--sm-tint-indigo-fg)]">
                    {item.trackingCode}
                  </span>
                  <Badge tone={CATEGORY_TONES[item.category]}>
                    {CATEGORY_LABELS[item.category]}
                  </Badge>
                  <Badge tone={STATUS_TONES[item.status]}>{STATUS_LABELS[item.status]}</Badge>
                  {item.shippedVersion && <Badge tone="ok">{item.shippedVersion}</Badge>}
                  {item.linkedWorkItemId && <Badge tone="accent">已转任务</Badge>}
                  <span className="ml-auto text-[11.5px] text-[var(--sm-text-muted)]">
                    {formatRelativeTime(item.createdAt)}
                  </span>
                </div>
                <p className="mt-1 truncate text-[13.5px] font-medium text-[var(--sm-text)]">
                  {item.title}
                </p>
                <div className="mt-1 flex items-center gap-3 text-[11.5px] text-[var(--sm-text-muted)]">
                  <span>{item.projectName}</span>
                  <span>{item.reporterName || '匿名访客'}</span>
                  {item.isPublic && <span>公开 · ▲ {item.upvoteCount}</span>}
                </div>
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
