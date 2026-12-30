import type { WorkItem, WorkItemPriority, WorkItemStatus } from '@solomast/api-client';
import { CheckCircleIcon } from '../../../../../shared/components/icons/glyphs';
import { DatePicker } from '../../../../../shared/components/ui/date-picker';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { EmptyState, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { WorkItemMeta } from '../../../../../shared/components/ui/work-item-meta';
import { cn } from '../../../../../shared/lib/cn';

const STATUS_OPTIONS: readonly { id: WorkItemStatus; label: string }[] = [
  { id: 'todo', label: '待办' },
  { id: 'doing', label: '进行中' },
  { id: 'review', label: '待验收' },
  { id: 'done', label: '已完成' },
];

const PRIORITY_OPTIONS: readonly {
  id: WorkItemPriority;
  label: string;
  tone: 'neutral' | 'accent' | 'warn' | 'error';
}[] = [
  { id: 'urgent', label: '紧急', tone: 'error' },
  { id: 'high', label: '高', tone: 'warn' },
  { id: 'medium', label: '中', tone: 'accent' },
  { id: 'low', label: '低', tone: 'neutral' },
];

export interface WorkItemListSectionProps {
  items: readonly WorkItem[];
  loading: boolean;
  projectMap: ReadonlyMap<string, string>;
  emptyTitle: string;
  emptyDescription: string;
  onToggleDone: (item: WorkItem) => void;
  onChangeStatus: (item: WorkItem, status: WorkItemStatus) => void;
  onChangePriority: (item: WorkItem, priority: WorkItemPriority) => void;
  onPlanDate: (item: WorkItem, nextIso: string | null) => void;
  onDelete: (item: WorkItem) => void;
  onOpenItem: (projectId: string, item: string) => void;
}

/** Project work links to its source. Only private reminders have scheduling controls. */
export function WorkItemListSection({
  items,
  loading,
  projectMap,
  emptyTitle,
  emptyDescription,
  onToggleDone,
  onChangeStatus,
  onChangePriority,
  onPlanDate,
  onDelete,
  onOpenItem,
}: WorkItemListSectionProps) {
  if (loading) {
    return (
      <SurfaceCard>
        <ListRowsSkeleton rows={4} />
      </SurfaceCard>
    );
  }

  if (items.length === 0) {
    return (
      <SurfaceCard>
        <EmptyState title={emptyTitle} description={emptyDescription} />
      </SurfaceCard>
    );
  }

  return (
    <div className="divide-y divide-[var(--sm-hairline)] rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-elevated)]">
      {items.map((item) => {
        const isDone = item.status === 'done';
        const projectId = item.projectId;
        if (projectId)
          return (
            <div
              key={item.id}
              className="flex flex-wrap items-center gap-3 px-4 py-3 hover:bg-[var(--sm-bg-hover)]"
            >
              <button
                type="button"
                className="flex min-w-0 flex-1 basis-48 cursor-pointer flex-col gap-1 text-left hover:underline"
                onClick={() => onOpenItem(projectId, item.id)}
              >
                <span
                  className={cn(
                    'text-[13.5px] font-medium [overflow-wrap:anywhere]',
                    isDone && 'text-[var(--sm-text-muted)] line-through',
                  )}
                >
                  {item.title}
                </span>
                <span className="text-[11.5px] text-[var(--sm-text-muted)]">
                  {projectMap.get(projectId) ?? '项目工作项'}
                  {item.details?.agentName && ` · ${item.details.agentName}`}
                  {item.plannedDate && ` · 计划 ${item.plannedDate}`}
                </span>
              </button>
              <WorkItemMeta item={item} />
            </div>
          );
        return (
          <div
            key={item.id}
            className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 transition-colors hover:bg-[var(--sm-bg-hover)]"
          >
            <div className="flex min-w-0 flex-1 items-start gap-3">
              <button
                type="button"
                aria-label={isDone ? `标记「${item.title}」为未完成` : `完成「${item.title}」`}
                aria-pressed={isDone}
                onClick={() => onToggleDone(item)}
                className={cn(
                  'mt-0.5 inline-flex h-5 w-5 shrink-0 cursor-pointer items-center justify-center rounded-full border transition-colors',
                  isDone
                    ? 'border-[var(--sm-tint-emerald-border)] bg-[var(--sm-tint-emerald-bg)] text-[var(--sm-tint-emerald-fg)]'
                    : 'border-[var(--sm-hairline-strong)] text-transparent hover:border-[var(--sm-focus-ring)]',
                )}
              >
                <CheckCircleIcon size={12} />
              </button>

              <div className="min-w-0 flex-1">
                <p
                  className={cn(
                    'break-words text-[13.5px] leading-[1.45]',
                    isDone
                      ? 'text-[var(--sm-text-muted)] line-through'
                      : 'font-medium text-[var(--sm-text)]',
                  )}
                >
                  {item.title}
                </p>
                <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11.5px] text-[var(--sm-text-muted)]">
                  <span>{item.status === 'inbox' ? '收集箱' : '个人事项'}</span>
                  {item.dueDate ? (
                    <>
                      <span className="opacity-40">·</span>
                      <span className="sm-mono">截止 {item.dueDate.slice(5)}</span>
                    </>
                  ) : null}
                </div>
              </div>
            </div>

            <div className="flex shrink-0 flex-wrap items-center gap-2">
              {item.status !== 'inbox' ? (
                <PopoverSelect
                  ariaLabel={`修改「${item.title}」状态`}
                  compact
                  align="right"
                  value={item.status}
                  options={STATUS_OPTIONS}
                  onChange={(next) => onChangeStatus(item, next as WorkItemStatus)}
                />
              ) : null}

              <PopoverSelect
                ariaLabel={`修改「${item.title}」优先级`}
                compact
                align="right"
                value={item.priority}
                options={PRIORITY_OPTIONS}
                onChange={(next) => onChangePriority(item, next as WorkItemPriority)}
              />

              <DatePicker
                align="right"
                value={item.plannedDate ?? ''}
                placeholder="排日程"
                ariaLabel={`调整「${item.title}」个人计划日期`}
                onChange={(next) => onPlanDate(item, next)}
                onClear={() => onPlanDate(item, null)}
              />

              <button
                type="button"
                onClick={() => onDelete(item)}
                className="cursor-pointer px-1.5 py-1 text-[11.5px] text-[var(--sm-text-muted)] hover:text-[var(--sm-tint-coral-fg)]"
              >
                删除
              </button>
            </div>
          </div>
        );
      })}
    </div>
  );
}
