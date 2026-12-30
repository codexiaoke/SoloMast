import type { ApprovalRecord, BackgroundTaskRecord } from '../../../../../core/workbench-store';
import { type SemanticTone, StatusDot } from '../../../../../shared/components/ui/badge';
import { cn } from '../../../../../shared/lib/cn';
import type { OperationsTab } from '../use-operations-page';

const TASK_STATUS_TONES: Record<BackgroundTaskRecord['status'], SemanticTone> = {
  paused_error: 'warn',
  running: 'accent',
  queued: 'neutral',
  succeeded: 'ok',
  canceled: 'neutral',
};

export interface OperationsListSectionProps {
  tab: OperationsTab;
  approvals: readonly ApprovalRecord[];
  tasks: readonly BackgroundTaskRecord[];
  selectedApprovalId: string | undefined;
  selectedTaskId: string | undefined;
  onSelectApproval: (id: string) => void;
  onSelectTask: (id: string) => void;
}

/** Clean master list for background tasks highlighting title, status, and timestamp. */
export function OperationsListSection({
  tasks,
  selectedTaskId,
  onSelectTask,
}: OperationsListSectionProps) {
  if (tasks.length === 0) {
    return (
      <p className="px-4 py-10 text-center text-[12.5px] text-[var(--sm-text-muted)]">
        当前没有后台任务记录。
      </p>
    );
  }

  return (
    <div className="divide-y divide-[var(--sm-hairline)]">
      {tasks.map((task) => {
        const active = task.id === selectedTaskId;
        const isLive = task.status === 'running' || task.status === 'queued';
        return (
          <button
            key={task.id}
            type="button"
            onClick={() => onSelectTask(task.id)}
            className={cn(
              'flex w-full cursor-pointer flex-col gap-1.5 px-4 py-3 text-left transition-colors',
              active ? 'bg-[var(--sm-bg-selected)]' : 'hover:bg-[var(--sm-bg-hover)]',
            )}
          >
            <p className="line-clamp-2 text-[13px] font-medium leading-[1.45] text-[var(--sm-text)]">
              {task.title}
            </p>
            <div className="flex items-center justify-between gap-2 text-[11px] text-[var(--sm-text-muted)]">
              <span className="inline-flex items-center gap-1.5">
                <StatusDot tone={TASK_STATUS_TONES[task.status]} pulse={isLive} />
                <span>{task.statusLabel}</span>
              </span>
              <span className="sm-mono shrink-0">{task.updatedAt}</span>
            </div>
            {isLive ? (
              <div className="mt-1 h-1 w-full overflow-hidden rounded-full bg-[var(--sm-bg-well)]">
                <div
                  style={{ width: `${task.progress}%` }}
                  className="h-full rounded-full bg-[var(--sm-chart-indigo)]"
                />
              </div>
            ) : null}
          </button>
        );
      })}
    </div>
  );
}
