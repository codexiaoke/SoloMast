import type { ProjectTaskItem } from '../../../../../core/workbench-store';
import { DistributionBar } from '../../../../../shared/components/charts/progress-charts';
import { Badge, type SemanticTone } from '../../../../../shared/components/ui/badge';
import { DatePicker } from '../../../../../shared/components/ui/date-picker';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { cn } from '../../../../../shared/lib/cn';

const STATUS_META: Record<ProjectTaskItem['status'], { label: string; tone: SemanticTone }> = {
  todo: { label: '待办', tone: 'neutral' },
  doing: { label: '进行中', tone: 'accent' },
  review: { label: '待验收', tone: 'warn' },
  done: { label: '已完成', tone: 'ok' },
};

export interface TasksSectionProps {
  tasks: readonly ProjectTaskItem[];
  onCycleStatus: (taskId: string) => void;
  onReschedule: (taskId: string, due: string) => void;
}

/** Interactive project task ledger pairing status distribution chart with click-to-cycle rows. */
export function TasksSection({ tasks, onCycleStatus, onReschedule }: TasksSectionProps) {
  const segments = [
    {
      id: 'done',
      label: '已完成',
      count: tasks.filter((t) => t.status === 'done').length,
      tone: 'emerald' as const,
    },
    {
      id: 'review',
      label: '待验收',
      count: tasks.filter((t) => t.status === 'review').length,
      tone: 'amber' as const,
    },
    {
      id: 'doing',
      label: '进行中',
      count: tasks.filter((t) => t.status === 'doing').length,
      tone: 'indigo' as const,
    },
    {
      id: 'todo',
      label: '待办',
      count: tasks.filter((t) => t.status === 'todo').length,
      tone: 'neutral' as const,
    },
  ];

  return (
    <SurfaceCard className="space-y-4">
      <SectionHeader
        title="研发任务与验收队列"
        subtitle="点击状态徽章可流转状态（待办 → 进行中 → 待验收 → 已完成），自动同步项目完成率"
        badge={<Badge tone="neutral">{tasks.length} 项任务</Badge>}
      />

      <DistributionBar segments={segments} />

      <div className="divide-y divide-[var(--sm-hairline)] border-t border-[var(--sm-hairline)]">
        {tasks.map((task) => {
          const meta = STATUS_META[task.status];
          return (
            <div key={task.id} className="flex flex-wrap items-center justify-between gap-3 py-2.5">
              <div className="flex min-w-0 flex-1 items-center gap-2.5">
                <button
                  type="button"
                  onClick={() => onCycleStatus(task.id)}
                  title="点击切换任务状态"
                  className="min-h-[24px] shrink-0 cursor-pointer"
                >
                  <Badge tone={meta.tone}>{meta.label}</Badge>
                </button>
                <span
                  className={cn(
                    'min-w-0 break-words text-[12.5px]',
                    task.status === 'done'
                      ? 'text-[var(--sm-text-muted)] line-through'
                      : 'font-medium text-[var(--sm-text)]',
                  )}
                >
                  {task.title}
                </span>
              </div>

              <div className="flex shrink-0 items-center gap-2">
                <Badge tone={task.priority === '高' ? 'error' : 'neutral'}>
                  优先级 · {task.priority}
                </Badge>
                <span className="text-[11.5px] text-[var(--sm-text-muted)]">{task.owner}</span>
                <DatePicker
                  value={task.due}
                  ariaLabel={`修改「${task.title}」的截止日期`}
                  onChange={(due) => onReschedule(task.id, due)}
                />
              </div>
            </div>
          );
        })}
      </div>
    </SurfaceCard>
  );
}
