import type { ApprovalRecord, ProjectTaskItem } from '../../../../../core/workbench-store';
import { CalendarIcon, ShieldIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

export interface AssignedProjectTask extends ProjectTaskItem {
  projectId: string;
  projectName: string;
}

export interface AssignedQueuesSectionProps {
  pendingApprovals: readonly ApprovalRecord[];
  assignedTasks: readonly AssignedProjectTask[];
  onOpenApproval: (approvalId: string) => void;
  onOpenProjectTasks: (projectId: string) => void;
}

/** Right-hand personal action queues combining pending approvals and cross-project owner tasks. */
export function AssignedQueuesSection({
  pendingApprovals,
  assignedTasks,
  onOpenApproval,
  onOpenProjectTasks,
}: AssignedQueuesSectionProps) {
  return (
    <div className="space-y-4">
      <SurfaceCard className="space-y-3">
        <SectionHeader
          title="等我拍板的审批"
          badge={<Badge tone="error">{pendingApprovals.length} 项待确认</Badge>}
        />
        <div className="divide-y divide-[var(--sm-hairline)]">
          {pendingApprovals.map((item) => (
            <button
              key={item.id}
              type="button"
              onClick={() => onOpenApproval(item.id)}
              className="flex min-h-[42px] w-full cursor-pointer items-center justify-between gap-2 py-2 text-left hover:bg-[var(--sm-bg-hover)]"
            >
              <span className="flex min-w-0 items-center gap-2 text-[12.5px] font-medium text-[var(--sm-text)]">
                <ShieldIcon size={14} className="shrink-0 text-[var(--sm-tint-amber-fg)]" />
                <span className="truncate">{item.title}</span>
              </span>
              <Badge tone={item.risk === 'high' ? 'error' : 'warn'}>{item.riskLabel}</Badge>
            </button>
          ))}
        </div>
      </SurfaceCard>

      <SurfaceCard className="space-y-3">
        <SectionHeader
          title="跨项目归属我的任务"
          badge={<Badge tone="accent">{assignedTasks.length} 项进行中</Badge>}
        />
        <div className="divide-y divide-[var(--sm-hairline)]">
          {assignedTasks.map((task) => (
            <button
              key={task.id}
              type="button"
              onClick={() => onOpenProjectTasks(task.projectId)}
              className="flex min-h-[42px] w-full cursor-pointer items-center justify-between gap-2 py-2 text-left hover:bg-[var(--sm-bg-hover)]"
            >
              <div className="min-w-0">
                <p className="truncate text-[12.5px] font-medium text-[var(--sm-text)]">
                  {task.title}
                </p>
                <p className="inline-flex items-center gap-1.5 text-[11px] text-[var(--sm-text-muted)]">
                  <CalendarIcon size={11} />
                  <span>
                    {task.projectName} · 截止 {task.due}
                  </span>
                </p>
              </div>
              <Badge tone={task.priority === '高' ? 'error' : 'neutral'}>{task.priority}</Badge>
            </button>
          ))}
        </div>
      </SurfaceCard>
    </div>
  );
}
