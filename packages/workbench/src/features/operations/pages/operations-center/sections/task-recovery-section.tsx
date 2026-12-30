import { useState } from 'react';

import type { BackgroundTaskRecord, HostResourcePoint } from '../../../../../core/workbench-store';
import { StepSegmentBar } from '../../../../../shared/components/charts/progress-charts';
import { ResourceTelemetryChart } from '../../../../../shared/components/charts/resource-telemetry-chart';
import {
  AlertIcon,
  CheckCircleIcon,
  ClockIcon,
} from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import {
  EmptyState,
  SectionHeader,
  SurfaceCard,
} from '../../../../../shared/components/ui/surface-card';
import { cn } from '../../../../../shared/lib/cn';

export interface TaskRecoverySectionProps {
  task: BackgroundTaskRecord | undefined;
  hostResources: readonly HostResourcePoint[];
  onRecheckDns: (taskId: string) => void;
  onResumeTask: (taskId: string) => void;
  onCancelTask: (taskId: string) => void;
  inMobileDrawer?: boolean;
}

/** Checkpoint recovery console showing step segment bar, DNS verification, and 2C2G host telemetry. */
export function TaskRecoverySection({
  task,
  hostResources,
  onRecheckDns,
  onResumeTask,
  onCancelTask,
  inMobileDrawer = false,
}: TaskRecoverySectionProps) {
  const [showCompletedSteps, setShowCompletedSteps] = useState(false);

  if (!task) {
    return (
      <div className="p-6">
        <EmptyState
          title="选择一条后台任务"
          description="查看单机资源锁排队状态、断点续跑步骤与宿主机负载曲线。"
        />
      </div>
    );
  }

  const completedSteps = task.steps.filter((s) => s.state === 'done');
  const activeOrPendingSteps = task.steps.filter((s) => s.state !== 'done');
  const visibleSteps =
    showCompletedSteps || activeOrPendingSteps.length === 0 ? task.steps : activeOrPendingSteps;

  return (
    <div className="flex flex-col gap-4 p-5">
      <div className="space-y-2 border-b border-[var(--sm-hairline)] pb-4">
        <div className="flex flex-wrap items-center gap-2">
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
          <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">
            {task.id} · {task.device}
          </span>
        </div>

        {!inMobileDrawer ? (
          <h2 className="text-[16.5px] font-semibold text-[var(--sm-text)]">{task.title}</h2>
        ) : null}

        <p className="text-[12px] text-[var(--sm-text-muted)]">{task.lockInfo}</p>
      </div>

      <SurfaceCard className="space-y-3">
        <SectionHeader
          title="步骤检查点进度"
          badge={
            <span className="sm-mono text-[11.5px] text-[var(--sm-text-muted)]">
              已完成 {completedSteps.length}/{task.steps.length} 步
            </span>
          }
          action={
            completedSteps.length > 0 && activeOrPendingSteps.length > 0 ? (
              <button
                type="button"
                onClick={() => setShowCompletedSteps((prev) => !prev)}
                className="min-h-[24px] cursor-pointer rounded px-2 text-[11.5px] text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
              >
                {showCompletedSteps ? '折叠已完成步骤' : `展开前 ${completedSteps.length} 步`}
              </button>
            ) : null
          }
        />

        <StepSegmentBar steps={task.steps} />

        {task.status === 'paused_error' && task.recoverySummary ? (
          <div
            className={cn(
              'rounded-[var(--sm-radius-md)] border px-3 py-2.5 text-[12px] leading-[1.55]',
              task.dnsChecked
                ? 'border-[var(--sm-tint-emerald-border)] bg-[var(--sm-tint-emerald-bg)] text-[var(--sm-tint-emerald-fg)]'
                : 'border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] text-[var(--sm-tint-amber-fg)]',
            )}
          >
            {task.dnsChecked ? (
              <span className="inline-flex items-center gap-1.5 font-semibold">
                <CheckCircleIcon size={14} />
                DNS 解析已复核生效（docusnap.xiaoke.dev → 43.138.x.x），点击下方按钮从第 8
                步安全续跑。
              </span>
            ) : (
              <span>{task.recoverySummary}</span>
            )}
          </div>
        ) : null}

        <ol className="divide-y divide-[var(--sm-hairline)]">
          {visibleSteps.map((step) => (
            <li key={step.no} className="flex items-start justify-between gap-3 py-2">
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
                  <p className="text-[12.5px] font-medium text-[var(--sm-text)]">{step.name}</p>
                  <p className="text-[11.5px] text-[var(--sm-text-muted)]">{step.note}</p>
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

        {task.status === 'paused_error' ? (
          <div className="flex flex-wrap items-center justify-end gap-2 border-t border-[var(--sm-hairline)] pt-3">
            <Button variant="secondary" size="md" onClick={() => onRecheckDns(task.id)}>
              重新检测 DNS
            </Button>
            <Button
              variant="primary"
              size="md"
              disabled={!task.dnsChecked}
              onClick={() => onResumeTask(task.id)}
            >
              从第 8 步续跑（复用前 7 步）
            </Button>
          </div>
        ) : null}

        {task.cancelable && (task.status === 'queued' || task.status === 'running') ? (
          <div className="flex justify-end border-t border-[var(--sm-hairline)] pt-3">
            <Button variant="danger-outline" size="sm" onClick={() => onCancelTask(task.id)}>
              取消后台任务
            </Button>
          </div>
        ) : null}
      </SurfaceCard>

      {task.residualResources && task.residualResources.length > 0 ? (
        <SurfaceCard className="space-y-2">
          <p className="text-[12px] font-semibold text-[var(--sm-text)]">
            已持久化产物与残留资源处置建议
          </p>
          <ul className="space-y-1">
            {task.residualResources.map((item) => (
              <li key={item} className="text-[12px] text-[var(--sm-text-muted)]">
                • {item}
              </li>
            ))}
          </ul>
        </SurfaceCard>
      ) : null}

      <SurfaceCard className="space-y-3">
        <SectionHeader
          title="执行节点 2C2G 资源余量"
          subtitle="确保并发任务与全量备份不挤占控制台与业务容器"
        />
        <ResourceTelemetryChart data={hostResources} />
      </SurfaceCard>
    </div>
  );
}
