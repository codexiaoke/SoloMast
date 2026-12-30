import type {
  ApprovalRecord,
  BackgroundTaskRecord,
  ScheduleItem,
} from '../../../../../core/workbench-store';
import { ClockIcon, ShieldIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, StatusDot } from '../../../../../shared/components/ui/badge';
import { DatePicker } from '../../../../../shared/components/ui/date-picker';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { cn } from '../../../../../shared/lib/cn';

export interface TriageScheduleSectionProps {
  pendingApprovals: readonly ApprovalRecord[];
  activeTasks: readonly BackgroundTaskRecord[];
  schedule: readonly ScheduleItem[];
  onInspectApproval: (approvalId: string) => void;
  onInspectTask: (taskId: string) => void;
  onToggleSchedule: (itemId: string) => void;
  onReschedule: (itemId: string, due: string) => void;
}

/** Bottom split pairing live operation triage with personal daily schedule controls. */
export function TriageScheduleSection({
  pendingApprovals,
  activeTasks,
  schedule,
  onInspectApproval,
  onInspectTask,
  onToggleSchedule,
  onReschedule,
}: TriageScheduleSectionProps) {
  const doneCount = schedule.filter((s) => s.done).length;

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <SurfaceCard className="flex flex-col gap-3">
        <SectionHeader
          title="后台运行与审批分诊"
          badge={<Badge tone="accent">{pendingApprovals.length + activeTasks.length} 项活跃</Badge>}
        />

        <div className="divide-y divide-[var(--sm-hairline)]">
          {pendingApprovals.map((approval) => (
            <button
              key={approval.id}
              type="button"
              onClick={() => onInspectApproval(approval.id)}
              className="flex min-h-[42px] w-full cursor-pointer items-center justify-between gap-3 py-2 text-left transition-colors hover:bg-[var(--sm-bg-hover)]"
            >
              <div className="flex min-w-0 items-center gap-2">
                <ShieldIcon size={14} className="shrink-0 text-[var(--sm-tint-amber-fg)]" />
                <div className="min-w-0">
                  <p className="truncate text-[12.5px] font-medium text-[var(--sm-text)]">
                    {approval.title}
                  </p>
                  <p className="truncate text-[11px] text-[var(--sm-text-muted)]">
                    {approval.projectName} · {approval.agent} · {approval.requestedAt}
                  </p>
                </div>
              </div>
              <Badge tone={approval.risk === 'high' ? 'error' : 'warn'}>{approval.riskLabel}</Badge>
            </button>
          ))}

          {activeTasks.map((task) => (
            <button
              key={task.id}
              type="button"
              onClick={() => onInspectTask(task.id)}
              className="flex min-h-[42px] w-full cursor-pointer items-center justify-between gap-3 py-2 text-left transition-colors hover:bg-[var(--sm-bg-hover)]"
            >
              <div className="flex min-w-0 items-center gap-2">
                <ClockIcon size={14} className="shrink-0 text-[var(--sm-tint-indigo-fg)]" />
                <div className="min-w-0">
                  <p className="truncate text-[12.5px] font-medium text-[var(--sm-text)]">
                    {task.title}
                  </p>
                  <p
                    title={task.lockInfo}
                    className="truncate text-[11px] text-[var(--sm-text-muted)]"
                  >
                    {task.lockInfo}
                  </p>
                </div>
              </div>
              <Badge tone={task.status === 'running' ? 'accent' : 'neutral'}>
                {task.statusLabel}
              </Badge>
            </button>
          ))}
        </div>
      </SurfaceCard>

      <SurfaceCard className="flex flex-col gap-3">
        <SectionHeader
          title="个人今日日程"
          badge={
            <Badge tone="neutral">
              已完成 {doneCount}/{schedule.length}
            </Badge>
          }
        />

        <ul className="divide-y divide-[var(--sm-hairline)]">
          {schedule.map((item) => (
            <li
              key={item.id}
              className="flex min-h-[42px] items-center justify-between gap-2.5 py-2"
            >
              <label className="flex min-w-0 flex-1 cursor-pointer items-start gap-2.5">
                <input
                  type="checkbox"
                  checked={item.done}
                  onChange={() => onToggleSchedule(item.id)}
                  className="sm-checkbox mt-0.5 shrink-0"
                />
                <span className="min-w-0">
                  <span
                    className={cn(
                      'block text-[12.5px] leading-[1.4]',
                      item.done
                        ? 'text-[var(--sm-text-muted)] line-through'
                        : 'font-medium text-[var(--sm-text)]',
                    )}
                  >
                    {item.title}
                  </span>
                  <span className="mt-0.5 inline-flex items-center gap-1.5 text-[11px] text-[var(--sm-text-muted)]">
                    {item.urgent && !item.done ? <StatusDot tone="error" /> : null}
                    <span>{item.project}</span>
                  </span>
                </span>
              </label>

              <DatePicker
                value={item.due}
                ariaLabel={`调整「${item.title}」的截止日期`}
                onChange={(due) => onReschedule(item.id, due)}
              />
            </li>
          ))}
        </ul>
      </SurfaceCard>
    </div>
  );
}
