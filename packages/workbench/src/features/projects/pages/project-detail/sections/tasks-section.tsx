import type { WorkItem, WorkItemPriority, WorkItemStatus } from '@solomast/api-client';
import { useState } from 'react';

import { CheckCircleIcon, PlusIcon } from '../../../../../shared/components/icons/glyphs';
import { Button } from '../../../../../shared/components/ui/button';
import { DatePicker } from '../../../../../shared/components/ui/date-picker';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { EmptyState, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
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

export interface TasksSectionProps {
  tasks: readonly WorkItem[];
  loading: boolean;
  creating: boolean;
  onCreateTask: (input: { title: string; priority: WorkItemPriority; dueDate: string }) => void;
  onToggleDone: (task: WorkItem) => void;
  onChangeStatus: (task: WorkItem, status: WorkItemStatus) => void;
  onChangePriority: (task: WorkItem, priority: WorkItemPriority) => void;
  onChangeDueDate: (task: WorkItem, dueDate: string | null) => void;
  onDeleteTask: (task: WorkItem) => void;
}

/** Real PostgreSQL-backed project task ledger synchronized with My Work. */
export function TasksSection({
  tasks,
  loading,
  creating,
  onCreateTask,
  onToggleDone,
  onChangeStatus,
  onChangePriority,
  onChangeDueDate,
  onDeleteTask,
}: TasksSectionProps) {
  const [title, setTitle] = useState('');
  const [priority, setPriority] = useState<WorkItemPriority>('medium');
  const [dueDate, setDueDate] = useState('');

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const cleaned = title.trim();
    if (!cleaned || creating) return;
    onCreateTask({ title: cleaned, priority, dueDate });
    setTitle('');
    setDueDate('');
  };

  const doneCount = tasks.filter((t) => t.status === 'done').length;

  return (
    <div className="space-y-4">
      <form
        onSubmit={handleSubmit}
        className="flex flex-col gap-2.5 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-3 sm:flex-row sm:items-center"
      >
        <input
          type="text"
          value={title}
          onChange={(event) => setTitle(event.target.value)}
          placeholder="新建项目任务，按回车添加…"
          aria-label="新建项目任务"
          className="h-9 min-w-0 flex-1 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
        />
        <div className="flex flex-wrap items-center gap-2">
          <PopoverSelect
            ariaLabel="选择新任务优先级"
            prefixLabel="优先级"
            compact
            value={priority}
            options={PRIORITY_OPTIONS}
            onChange={(next) => setPriority(next as WorkItemPriority)}
          />
          <DatePicker
            value={dueDate}
            placeholder="截止日"
            ariaLabel="设置项目任务截止日期"
            onChange={setDueDate}
            onClear={() => setDueDate('')}
          />
          <Button variant="primary" size="sm" type="submit" disabled={!title.trim() || creating}>
            <PlusIcon size={13} />
            {creating ? '添加中…' : '添加任务'}
          </Button>
        </div>
      </form>

      {loading ? (
        <SurfaceCard>
          <ListRowsSkeleton rows={3} />
        </SurfaceCard>
      ) : tasks.length === 0 ? (
        <SurfaceCard>
          <EmptyState
            title="还没有项目任务"
            description="在上方快速新建任务，所有任务都会自动同步到「我的日程」。"
          />
        </SurfaceCard>
      ) : (
        <div className="space-y-2">
          <div className="flex items-center justify-between text-[12px] text-[var(--sm-text-muted)]">
            <span>共 {tasks.length} 项任务</span>
            <span className="sm-mono">
              已完成 {doneCount}/{tasks.length}
            </span>
          </div>

          <div className="divide-y divide-[var(--sm-hairline)] rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-elevated)]">
            {tasks.map((task) => {
              const isDone = task.status === 'done';
              return (
                <div
                  key={task.id}
                  className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 transition-colors hover:bg-[var(--sm-bg-hover)]"
                >
                  <div className="flex min-w-0 flex-1 items-center gap-3">
                    <button
                      type="button"
                      aria-label={
                        isDone ? `标记「${task.title}」为未完成` : `完成「${task.title}」`
                      }
                      aria-pressed={isDone}
                      onClick={() => onToggleDone(task)}
                      className={cn(
                        'inline-flex h-5 w-5 shrink-0 cursor-pointer items-center justify-center rounded-full border transition-colors',
                        isDone
                          ? 'border-[var(--sm-tint-emerald-border)] bg-[var(--sm-tint-emerald-bg)] text-[var(--sm-tint-emerald-fg)]'
                          : 'border-[var(--sm-hairline-strong)] text-transparent hover:border-[var(--sm-focus-ring)]',
                      )}
                    >
                      <CheckCircleIcon size={12} />
                    </button>
                    <span
                      className={cn(
                        'min-w-0 break-words text-[13.5px]',
                        isDone
                          ? 'text-[var(--sm-text-muted)] line-through'
                          : 'font-medium text-[var(--sm-text)]',
                      )}
                    >
                      {task.title}
                    </span>
                  </div>

                  <div className="flex shrink-0 flex-wrap items-center gap-2">
                    <PopoverSelect
                      ariaLabel={`修改「${task.title}」状态`}
                      compact
                      align="right"
                      value={task.status}
                      options={STATUS_OPTIONS}
                      onChange={(next) => onChangeStatus(task, next as WorkItemStatus)}
                    />
                    <PopoverSelect
                      ariaLabel={`修改「${task.title}」优先级`}
                      compact
                      align="right"
                      value={task.priority}
                      options={PRIORITY_OPTIONS}
                      onChange={(next) => onChangePriority(task, next as WorkItemPriority)}
                    />
                    <DatePicker
                      value={task.dueDate ?? ''}
                      placeholder="截止日"
                      ariaLabel={`修改「${task.title}」截止日期`}
                      onChange={(next) => onChangeDueDate(task, next)}
                      onClear={() => onChangeDueDate(task, null)}
                    />
                    <button
                      type="button"
                      onClick={() => onDeleteTask(task)}
                      className="cursor-pointer px-1.5 py-1 text-[11.5px] text-[var(--sm-text-muted)] hover:text-[var(--sm-tint-coral-fg)]"
                    >
                      删除
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}
    </div>
  );
}
