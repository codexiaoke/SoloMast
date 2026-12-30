import type { WorkItem, WorkItemPriority, WorkItemStatus } from '@solomast/api-client';
import { cn } from '../../lib/cn';
import { AlertIcon, CalendarIcon } from '../icons/glyphs';
import { StatusDot } from './badge';
import { getTodayIsoDate, getTomorrowIsoDate } from './date-picker-calendar';
import type { PopoverSelectOption } from './popover-select';

/** Canonical status labels shared by schedule and project views. */
export const statuses: PopoverSelectOption<WorkItemStatus>[] = [
  { id: 'inbox', label: '收件箱', tone: 'neutral' },
  { id: 'todo', label: '待办', tone: 'neutral' },
  { id: 'doing', label: '进行中', tone: 'accent' },
  { id: 'review', label: '评审中', tone: 'warn' },
  { id: 'done', label: '已完成', tone: 'ok' },
  { id: 'canceled', label: '已取消', tone: 'neutral' },
];

/** Priority order for project filters, labels and sorting. */
export const priorities: PopoverSelectOption<WorkItemPriority>[] = [
  { id: 'urgent', label: '紧急', tone: 'error' },
  { id: 'high', label: '高', tone: 'warn' },
  { id: 'medium', label: '中', tone: 'accent' },
  { id: 'low', label: '低', tone: 'neutral' },
];

function PriorityMark({ value }: { value: WorkItemPriority }) {
  if (value === 'urgent') return <AlertIcon size={14} className="text-[var(--sm-tint-coral-fg)]" />;
  const level = { low: 1, medium: 2, high: 3 }[value];
  return (
    <span
      aria-hidden="true"
      className={cn(
        'inline-flex h-[13px] shrink-0 items-end gap-0.5',
        value === 'high' && 'text-[var(--sm-tint-amber-fg)]',
      )}
    >
      {[4, 8, 12].map((height, index) => (
        <span
          key={height}
          className={cn('w-[3px] rounded-[1px] bg-current', index >= level && 'opacity-25')}
          style={{ height }}
        />
      ))}
    </span>
  );
}

/** Displays project progress without editable controls on any workbench surface. */
export function WorkItemMeta({ item, board = false }: { item: WorkItem; board?: boolean }) {
  const status = statuses.find((s) => s.id === item.status);
  const priority = priorities.find((p) => p.id === item.priority);
  const due = item.dueDate;
  const today = getTodayIsoDate();
  const overdue = due && due < today && item.status !== 'done' && item.status !== 'canceled';
  return (
    <div
      className={cn(
        'ml-auto items-center gap-2 text-[12px] text-[var(--sm-text-muted)]',
        board ? 'flex w-full justify-between' : 'grid grid-cols-[66px_54px_100px]',
      )}
    >
      {!board && (
        <span className="inline-flex items-center gap-1.5">
          <StatusDot tone={status?.tone ?? 'neutral'} />
          {status?.label}
        </span>
      )}
      <span className="inline-flex items-center gap-1.5" title="优先级">
        <PriorityMark value={item.priority} />
        {priority?.label}
      </span>
      {due ? (
        <time
          dateTime={due}
          title={`截止日期 ${due}`}
          className={cn(
            'sm-mono flex items-center justify-end gap-1 text-[11.5px]',
            overdue && 'text-[var(--sm-tint-amber-fg)]',
          )}
        >
          <CalendarIcon size={13} />
          {due === today ? '今天' : due === getTomorrowIsoDate() ? '明天' : due}
        </time>
      ) : (
        <span className="text-right opacity-60" title="未设截止日期">
          —
        </span>
      )}
    </div>
  );
}
