import { useState } from 'react';

import type { BackgroundTaskRecord } from '../../../../../core/workbench-store';
import { StepSegmentBar } from '../../../../../shared/components/charts/progress-charts';
import {
  AlertIcon,
  CheckCircleIcon,
  ClockIcon,
} from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { cn } from '../../../../../shared/lib/cn';

export interface TaskRecoverySectionProps {
  task: BackgroundTaskRecord | undefined;
  onCancelTask: (taskId: string) => void;
  inMobileDrawer?: boolean;
}

/** Focused background task inspector leading with task title, clear status, and execution steps. */
export function TaskRecoverySection({
  task,
  onCancelTask,
  inMobileDrawer = false,
}: TaskRecoverySectionProps) {
  const [showCompletedSteps, setShowCompletedSteps] = useState(false);

  if (!task) {
    return (
      <div className="p-6">
        <EmptyState
          title="选择一条后台任务"
          description="点击左侧任务查看执行进度、步骤记录或失败原因。"
        />
      </div>
    );
  }

  const completedSteps = task.steps.filter((s) => s.state === 'done');
  const activeOrPendingSteps = task.steps.filter((s) => s.state !== 'done');
  const visibleSteps =
    showCompletedSteps || activeOrPendingSteps.length === 0 ? task.steps : activeOrPendingSteps;

  return (
    <div className="mx-auto flex w-full max-w-[740px] flex-col gap-5 px-6 py-6">
      <header className="space-y-2.5 border-b border-[var(--sm-hairline)] pb-4">
        {!inMobileDrawer ? (
          <h2 className="text-[18px] font-semibold leading-[1.35] text-[var(--sm-text)]">
            {task.title}
          </h2>
        ) : null}

        <div className="flex flex-wrap items-center gap-2.5 text-[12px] text-[var(--sm-text-muted)]">
          <Badge
            tone={
              task.status === 'paused_error'
                ? 'warn'
                : task.status === 'succeeded'
                  ? 'ok'
                  : 'accent'
            }
          >
            {task.statusLabel}
          </Badge>
          <span>{task.device}</span>
          <span className="opacity-40">·</span>
          <span className="sm-mono">{task.updatedAt}</span>
        </div>
      </header>

      {task.status === 'paused_error' && task.recoverySummary ? (
        <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] px-3.5 py-3 text-[13px] leading-[1.6] text-[var(--sm-tint-amber-fg)]">
          {task.recoverySummary}
        </div>
      ) : null}

      <SurfaceCard className="space-y-3.5">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-baseline gap-2">
            <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">执行步骤</h3>
            <span className="sm-mono text-[11.5px] text-[var(--sm-text-muted)]">
              {completedSteps.length}/{task.steps.length}
            </span>
          </div>
          {completedSteps.length > 0 && activeOrPendingSteps.length > 0 ? (
            <button
              type="button"
              onClick={() => setShowCompletedSteps((prev) => !prev)}
              className="cursor-pointer text-[11.5px] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]"
            >
              {showCompletedSteps ? '折叠已完成步骤' : `展开前 ${completedSteps.length} 步`}
            </button>
          ) : null}
        </div>

        <StepSegmentBar steps={task.steps} />

        <ol className="divide-y divide-[var(--sm-hairline)]">
          {visibleSteps.map((step) => (
            <li key={step.no} className="flex items-start justify-between gap-3 py-2.5">
              <div className="flex min-w-0 items-start gap-2.5">
                <span
                  className={cn(
                    'sm-mono mt-0.5 inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[10.5px] font-semibold',
                    step.state === 'done' &&
                      'bg-[var(--sm-tint-emerald-bg)] text-[var(--sm-tint-emerald-fg)]',
                    step.state === 'failed' &&
                      'bg-[var(--sm-tint-coral-bg)] text-[var(--sm-tint-coral-fg)]',
                    step.state === 'active' &&
                      'bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]',
                    step.state === 'pending' &&
                      'bg-[var(--sm-bg-well)] text-[var(--sm-text-muted)]',
                  )}
                >
                  {step.no}
                </span>
                <div className="min-w-0">
                  <p className="text-[13px] font-medium text-[var(--sm-text)]">{step.name}</p>
                  <p className="text-[12px] text-[var(--sm-text-muted)]">{step.note}</p>
                </div>
              </div>
              <span className="mt-0.5 shrink-0">
                {step.state === 'done' ? (
                  <CheckCircleIcon size={14} className="text-[var(--sm-tint-emerald-fg)]" />
                ) : step.state === 'failed' ? (
                  <AlertIcon size={14} className="text-[var(--sm-tint-coral-fg)]" />
                ) : (
                  <ClockIcon size={14} className="text-[var(--sm-text-muted)]" />
                )}
              </span>
            </li>
          ))}
        </ol>

        {task.cancelable && (task.status === 'queued' || task.status === 'running') ? (
          <div className="flex justify-end border-t border-[var(--sm-hairline)] pt-3">
            <Button variant="danger-outline" size="sm" onClick={() => onCancelTask(task.id)}>
              取消后台任务
            </Button>
          </div>
        ) : null}
      </SurfaceCard>
    </div>
  );
}
