import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { DistributionBar } from '../../../../shared/components/charts/progress-charts';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge, StatusDot } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { DatePicker } from '../../../../shared/components/ui/date-picker';
import { PreviewDataBanner } from '../../../../shared/components/ui/preview-banner';
import { SectionHeader, SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { cn } from '../../../../shared/lib/cn';
import {
  useOverviewDashboard,
  useRescheduleItem,
  useToggleScheduleItem,
} from '../../api/use-overview-data';
import { AssignedQueuesSection } from './sections/assigned-queues-section';

/** Personal work inbox aggregating approvals waiting on the owner, assigned tasks, and daily schedule. */
export function MyWorkPage() {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);
  const [onlyOpen, setOnlyOpen] = useState(false);

  const dashboard = useOverviewDashboard(workspace.id);
  const toggleSchedule = useToggleScheduleItem(workspace.id);
  const reschedule = useRescheduleItem(workspace.id);

  const schedule = dashboard.data?.schedule ?? [];
  const pendingApprovals = dashboard.data?.pendingApprovals ?? [];
  const assignedTasks = (dashboard.data?.projects ?? []).flatMap((project) =>
    project.tasks
      .filter((task) => task.owner === '小克' && task.status !== 'done')
      .map((task) => ({ ...task, projectId: project.id, projectName: project.name })),
  );

  const visibleSchedule = onlyOpen ? schedule.filter((s) => !s.done) : schedule;
  const doneCount = schedule.filter((s) => s.done).length;

  return (
    <PageShell
      eyebrow="个人工作流与日程"
      title="我的工作与日程"
      description="集中收敛等我拍板的审批、跨项目指派给我的未完任务以及今日个人安排。"
      actions={
        <Button variant="secondary" size="sm" onClick={() => setOnlyOpen((prev) => !prev)}>
          {onlyOpen ? '显示全部日程' : '仅看未完成'}
        </Button>
      }
    >
      <PreviewDataBanner
        milestone="个人日程与跨项目指派待办将在 M4（B13）接入后端"
        detail="当前为预览数据"
      />

      <SurfaceCard className="space-y-3">
        <SectionHeader title="今日个人工作负载构成" />
        <DistributionBar
          segments={[
            { id: 'approvals', label: '待审批', count: pendingApprovals.length, tone: 'coral' },
            { id: 'tasks', label: '跨项目待办', count: assignedTasks.length, tone: 'indigo' },
            { id: 'open', label: '未完日程', count: schedule.length - doneCount, tone: 'amber' },
            { id: 'done', label: '已完成', count: doneCount, tone: 'emerald' },
          ]}
        />
      </SurfaceCard>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <SurfaceCard className="space-y-3">
          <SectionHeader
            title="今日日程安排"
            badge={
              <Badge tone="neutral">
                已完成 {doneCount}/{schedule.length}
              </Badge>
            }
          />
          <ul className="divide-y divide-[var(--sm-hairline)]">
            {visibleSchedule.map((item) => (
              <li
                key={item.id}
                className="flex min-h-[44px] items-center justify-between gap-2.5 py-2"
              >
                <label className="flex min-w-0 flex-1 cursor-pointer items-start gap-2.5">
                  <input
                    type="checkbox"
                    checked={item.done}
                    onChange={() => toggleSchedule.mutate(item.id)}
                    className="sm-checkbox mt-0.5 shrink-0"
                  />
                  <span className="min-w-0">
                    <span
                      className={cn(
                        'block text-[12.5px] leading-[1.45]',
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
                  onChange={(due) =>
                    reschedule.mutate(
                      { itemId: item.id, due },
                      { onSuccess: () => showToast(`已调整截止日期至 ${due}`) },
                    )
                  }
                />
              </li>
            ))}
          </ul>
        </SurfaceCard>

        <AssignedQueuesSection
          pendingApprovals={pendingApprovals}
          assignedTasks={assignedTasks}
          onOpenApproval={(approvalId) =>
            void navigate({
              to: '/operations',
              search: { tab: 'approvals', selectedId: approvalId },
            })
          }
          onOpenProjectTasks={(projectId) =>
            void navigate({
              to: '/projects/$projectId',
              params: { projectId },
              search: { tab: 'tasks' },
            })
          }
        />
      </div>
    </PageShell>
  );
}
