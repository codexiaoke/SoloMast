import type { BackgroundTask } from '@solomast/api-client';

import type { BackgroundTaskRecord, TaskStep } from './workbench-store';

function formatTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
}

function mapTaskStatus(
  status: BackgroundTask['status'],
  progress: number | null | undefined,
  currentStep: string,
): { uiStatus: BackgroundTaskRecord['status']; label: string } {
  switch (status) {
    case 'queued':
      return { uiStatus: 'queued', label: '队列等待中' };
    case 'running':
      return {
        uiStatus: 'running',
        label: progress != null ? `运行中 · ${progress}%` : `运行中 · ${currentStep || '执行中'}`,
      };
    case 'canceling':
      return { uiStatus: 'queued', label: '正在收敛取消…' };
    case 'succeeded':
      return { uiStatus: 'succeeded', label: '执行成功' };
    case 'canceled':
      return { uiStatus: 'canceled', label: '已取消' };
    case 'failed':
      return { uiStatus: 'paused_error', label: '执行失败' };
  }
}

function buildSteps(task: BackgroundTask): TaskStep[] {
  const isDone = task.status === 'succeeded';
  const isFailed = task.status === 'failed';
  const isCanceled = task.status === 'canceled';
  const isRunning = task.status === 'running' || task.status === 'canceling';

  return [
    {
      no: 1,
      name: '事务入队与 River 调度',
      state: 'done',
      note: `${formatTime(task.createdAt)} · 队列 ${task.queue}`,
    },
    {
      no: 2,
      name: task.currentStep || `执行 ${task.kind} 任务`,
      state: isDone ? 'done' : isFailed || isCanceled ? 'failed' : isRunning ? 'active' : 'pending',
      note:
        task.errorMessage ||
        (task.progress != null ? `当前进度 ${task.progress}%` : `状态：${task.status}`),
    },
    {
      no: 3,
      name: '沉淀结果与广播 SSE 事件',
      state: isDone ? 'done' : isFailed || isCanceled ? 'failed' : 'pending',
      note: task.finishedAt
        ? `结束于 ${formatTime(task.finishedAt)}`
        : '完成后自动刷新关联页面与时间线',
    },
  ];
}

/**
 * Adapts a persisted OpenAPI BackgroundTask into the workbench BackgroundTaskRecord
 * view model shared by Operations Center, Overview, and Shell alert badges.
 */
export function mapApiTaskToRecord(task: BackgroundTask): BackgroundTaskRecord {
  const { uiStatus, label } = mapTaskStatus(task.status, task.progress, task.currentStep);
  const cancelable = task.status === 'queued' || task.status === 'running';

  return {
    id: task.id,
    title: task.title,
    projectId: task.projectId ?? null,
    projectName: task.resourceType
      ? `${task.resourceType} · ${task.resourceId || task.kind}`
      : task.kind,
    type: task.kind,
    device: `River 队列 · ${task.queue}`,
    status: uiStatus,
    statusLabel: label,
    progress: task.progress ?? (task.status === 'succeeded' ? 100 : 0),
    lockInfo: `operationId: ${task.operationId} · 队列 ${task.queue}`,
    updatedAt: formatTime(task.updatedAt),
    cancelable,
    recoverySummary: task.errorMessage || undefined,
    steps: buildSteps(task),
  };
}
