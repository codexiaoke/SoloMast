import type { ApprovalRecord, BackgroundTaskRecord } from '../../../../../core/workbench-store';
import { Badge, type SemanticTone } from '../../../../../shared/components/ui/badge';
import { cn } from '../../../../../shared/lib/cn';
import type { OperationsTab } from '../use-operations-page';

const APPROVAL_STATUS_META: Record<
  ApprovalRecord['status'],
  { label: string; tone: SemanticTone }
> = {
  pending: { label: '待审批', tone: 'warn' },
  approved: { label: '已批准', tone: 'ok' },
  rejected: { label: '已拒绝', tone: 'error' },
};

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

/** Master queue column switching cleanly between human approvals and background task recovery. */
export function OperationsListSection({
  tab,
  approvals,
  tasks,
  selectedApprovalId,
  selectedTaskId,
  onSelectApproval,
  onSelectTask,
}: OperationsListSectionProps) {
  if (tab === 'approvals') {
    return (
      <div className="divide-y divide-[var(--sm-hairline)]">
        {approvals.map((item) => {
          const active = item.id === selectedApprovalId;
          const statusMeta = APPROVAL_STATUS_META[item.status];
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => onSelectApproval(item.id)}
              className={cn(
                'flex w-full cursor-pointer flex-col gap-2 px-4 py-3 text-left transition-colors',
                active ? 'bg-[var(--sm-bg-selected)]' : 'hover:bg-[var(--sm-bg-hover)]',
              )}
            >
              <div className="flex flex-wrap items-center justify-between gap-1.5">
                <Badge
                  tone={
                    item.risk === 'high' ? 'error' : item.risk === 'medium' ? 'warn' : 'neutral'
                  }
                >
                  {item.riskLabel}
                </Badge>
                <Badge tone={statusMeta.tone}>{statusMeta.label}</Badge>
              </div>
              <p className="text-[12.5px] font-medium leading-[1.45] text-[var(--sm-text)]">
                {item.title}
              </p>
              <div className="flex items-center justify-between gap-2 text-[11px] text-[var(--sm-text-muted)]">
                <span className="truncate">
                  {item.projectName} · {item.agent}
                </span>
                <span className="sm-mono shrink-0">{item.requestedAt}</span>
              </div>
            </button>
          );
        })}
      </div>
    );
  }

  return (
    <div className="divide-y divide-[var(--sm-hairline)]">
      {tasks.map((task) => {
        const active = task.id === selectedTaskId;
        return (
          <button
            key={task.id}
            type="button"
            onClick={() => onSelectTask(task.id)}
            className={cn(
              'flex w-full cursor-pointer flex-col gap-2 px-4 py-3 text-left transition-colors',
              active ? 'bg-[var(--sm-bg-selected)]' : 'hover:bg-[var(--sm-bg-hover)]',
            )}
          >
            <div className="flex items-center justify-between gap-2">
              <Badge tone={TASK_STATUS_TONES[task.status]}>{task.statusLabel}</Badge>
              <span className="sm-mono text-[10.5px] text-[var(--sm-text-muted)]">
                {task.updatedAt}
              </span>
            </div>
            <p className="text-[12.5px] font-medium leading-[1.45] text-[var(--sm-text)]">
              {task.title}
            </p>
            <p title={task.lockInfo} className="truncate text-[11px] text-[var(--sm-text-muted)]">
              {task.lockInfo}
            </p>
            <div className="h-1 w-full overflow-hidden rounded-full bg-[var(--sm-bg-well)]">
              <div
                style={{ width: `${task.progress}%` }}
                className={cn(
                  'h-full rounded-full',
                  task.status === 'paused_error'
                    ? 'bg-[var(--sm-chart-amber)]'
                    : task.status === 'succeeded'
                      ? 'bg-[var(--sm-chart-emerald)]'
                      : 'bg-[var(--sm-chart-indigo)]',
                )}
              />
            </div>
          </button>
        );
      })}
    </div>
  );
}
