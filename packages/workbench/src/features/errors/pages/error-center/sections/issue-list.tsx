import type { ErrorIssue } from '@solomast/api-client';

import { Badge, StatusDot } from '../../../../../shared/components/ui/badge';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { cn } from '../../../../../shared/lib/cn';
import {
  ERROR_LEVEL_META,
  ERROR_PLATFORM_LABELS,
  formatErrorTime,
  ISSUE_STATUS_META,
} from '../../../components/error-controls';

export interface ErrorIssueListProps {
  items: readonly ErrorIssue[];
  loading: boolean;
  selectedId: string;
  onSelect: (id: string) => void;
}

/** Master list of aggregated application error issues sorted by most recent occurrence. */
export function ErrorIssueList({ items, loading, selectedId, onSelect }: ErrorIssueListProps) {
  if (loading) {
    return (
      <div className="p-3">
        <ListRowsSkeleton rows={5} />
      </div>
    );
  }

  if (items.length === 0) {
    return (
      <div className="px-5 py-12 text-center">
        <p className="text-[13px] font-medium text-[var(--sm-text)]">当前筛选下没有异常记录</p>
        <p className="mt-1 text-[12px] leading-[1.5] text-[var(--sm-text-muted)]">
          点击右上角「接入配置」为项目开启异常采集，或发送一条测试异常验证链路。
        </p>
      </div>
    );
  }

  return (
    <div className="divide-y divide-[var(--sm-hairline)]">
      {items.map((item) => {
        const active = item.id === selectedId;
        const st = ISSUE_STATUS_META[item.status];
        const lv = ERROR_LEVEL_META[item.level];
        return (
          <button
            key={item.id}
            type="button"
            onClick={() => onSelect(item.id)}
            className={cn(
              'flex w-full cursor-pointer flex-col gap-1.5 px-4 py-3 text-left transition-colors',
              active ? 'bg-[var(--sm-bg-selected)]' : 'hover:bg-[var(--sm-bg-hover)]',
            )}
          >
            <div className="flex items-center justify-between gap-2">
              <div className="flex min-w-0 items-center gap-1.5">
                <StatusDot tone={lv.tone} />
                <span className="sm-mono text-[11px] font-medium text-[var(--sm-text-muted)]">
                  {item.shortCode}
                </span>
                <Badge tone={st.tone}>{st.label}</Badge>
                {item.isTest ? <Badge tone="neutral">测试</Badge> : null}
              </div>
              <span className="shrink-0 text-[11px] text-[var(--sm-text-muted)]">
                {formatErrorTime(item.lastSeenAt)}
              </span>
            </div>

            <p className="line-clamp-2 text-[13px] font-semibold leading-[1.4] text-[var(--sm-text)]">
              {item.title}
            </p>

            {item.culprit ? (
              <p className="sm-mono truncate text-[11px] text-[var(--sm-text-muted)]">
                {item.culprit}
              </p>
            ) : null}

            <div className="flex flex-wrap items-center justify-between gap-2 pt-0.5 text-[11px] text-[var(--sm-text-muted)]">
              <span className="truncate">
                {item.projectName} · {ERROR_PLATFORM_LABELS[item.platform]} · {item.environment}
                {item.lastRelease ? ` · ${item.lastRelease}` : ''}
              </span>
              <span className="sm-mono shrink-0">
                {item.eventCount} 次 · 影响{' '}
                {item.affectedUsersKnown ? `${item.affectedUsersCount} 人` : '未知'}
              </span>
            </div>
          </button>
        );
      })}
    </div>
  );
}
