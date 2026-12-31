import type { FeedbackItem, FeedbackStatus, Project } from '@solomast/api-client';
import { SearchIcon } from '../../../../../shared/components/icons/glyphs';
import { StatusDot } from '../../../../../shared/components/ui/badge';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { cn } from '../../../../../shared/lib/cn';
import { formatRelativeTime, STATUS_LABELS, STATUS_TONES } from '../../../components/feedback-meta';

export type StatusFilter = 'all' | FeedbackStatus;

const STATUS_TABS: ReadonlyArray<{ id: StatusFilter; label: string }> = [
  { id: 'all', label: '全部' },
  { id: 'triage', label: '待分诊' },
  { id: 'planned', label: '已规划' },
  { id: 'in_progress', label: '开发中' },
  { id: 'shipped', label: '已上线' },
  { id: 'closed', label: '已关闭' },
];

interface Props {
  items: FeedbackItem[];
  projects: Project[];
  loading: boolean;
  selectedId?: string;
  projectId: string;
  statusFilter: StatusFilter;
  query: string;
  onProjectChange: (next: string) => void;
  onStatusChange: (next: StatusFilter) => void;
  onQueryChange: (next: string) => void;
  onSelect: (id: string) => void;
}

export function FeedbackList({
  items,
  projects,
  loading,
  selectedId,
  projectId,
  statusFilter,
  query,
  onProjectChange,
  onStatusChange,
  onQueryChange,
  onSelect,
}: Props) {
  const projectOptions = [
    { id: '', label: '全部项目' },
    ...projects.map((p) => ({ id: p.id, label: p.name })),
  ];

  return (
    <div className="flex flex-col">
      <div className="space-y-2.5 border-b border-[var(--sm-hairline)] p-3">
        <div className="flex items-center gap-2">
          <div className="sm-input-shell flex min-w-0 flex-1 items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5">
            <SearchIcon size={13} className="shrink-0 text-[var(--sm-text-muted)]" />
            <input
              type="search"
              value={query}
              onChange={(e) => onQueryChange(e.target.value)}
              placeholder="搜索标题或追踪码…"
              aria-label="搜索反馈"
              className="h-8 w-full bg-transparent text-[12.5px] text-[var(--sm-text)] outline-none placeholder:text-[var(--sm-text-muted)]"
            />
          </div>
          {projects.length > 0 ? (
            <PopoverSelect
              ariaLabel="按项目筛选"
              compact
              align="right"
              value={projectId}
              options={projectOptions}
              onChange={onProjectChange}
            />
          ) : null}
        </div>

        <div className="flex flex-wrap gap-1" role="tablist" aria-label="反馈状态筛选">
          {STATUS_TABS.map((tab) => {
            const active = tab.id === statusFilter;
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => onStatusChange(tab.id)}
                className={cn(
                  'min-h-[26px] cursor-pointer rounded-[6px] px-2 text-[11.5px] font-medium transition-colors',
                  active
                    ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                    : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                )}
              >
                {tab.label}
              </button>
            );
          })}
        </div>
      </div>

      <div className="divide-y divide-[var(--sm-hairline)]">
        {loading ? (
          <ListRowsSkeleton rows={5} />
        ) : items.length === 0 ? (
          <p className="px-4 py-12 text-center text-[12.5px] text-[var(--sm-text-muted)]">
            没有符合筛选条件的反馈记录。
          </p>
        ) : (
          items.map((item) => {
            const active = item.id === selectedId;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => onSelect(item.id)}
                className={cn(
                  'block w-full cursor-pointer px-3.5 py-3 text-left transition-colors',
                  active ? 'bg-[var(--sm-bg-selected)]' : 'hover:bg-[var(--sm-bg-hover)]',
                )}
              >
                <div className="flex items-start justify-between gap-2">
                  <p className="line-clamp-2 text-[13px] font-medium leading-[1.45] text-[var(--sm-text)]">
                    {item.title}
                  </p>
                  {item.isPublic && item.upvoteCount > 0 ? (
                    <span className="sm-mono shrink-0 rounded bg-[var(--sm-bg-pill)] px-1.5 py-0.5 text-[11px] text-[var(--sm-text-muted)]">
                      ▲ {item.upvoteCount}
                    </span>
                  ) : null}
                </div>
                <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-[var(--sm-text-muted)]">
                  <span className="inline-flex shrink-0 items-center gap-1.5 font-medium text-[var(--sm-text)]">
                    <StatusDot tone={STATUS_TONES[item.status]} />
                    {STATUS_LABELS[item.status]}
                  </span>
                  <span className="opacity-40">·</span>
                  <span className="sm-mono">{item.trackingCode}</span>
                  <span className="opacity-40">·</span>
                  <span className="truncate">{item.projectName}</span>
                  <span className="ml-auto shrink-0">{formatRelativeTime(item.createdAt)}</span>
                </div>
              </button>
            );
          })
        )}
      </div>
    </div>
  );
}
