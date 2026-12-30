import { PageShell, SplitWorkbench } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { Drawer } from '../../../../shared/components/ui/dialog-shells';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import { OperationsListSection } from './sections/operations-list-section';
import { TaskRecoverySection } from './sections/task-recovery-section';
import { type OperationsTab, useOperationsPage } from './use-operations-page';

export interface OperationsCenterPageProps {
  initialTab?: OperationsTab;
  initialSelectedId?: string;
}

/** Real background task monitor and unconnected placeholder for the future approval center. */
export function OperationsCenterPage({
  initialTab = 'tasks',
  initialSelectedId,
}: OperationsCenterPageProps) {
  const state = useOperationsPage(initialTab, initialSelectedId);
  const { tab, activeTask } = state;

  if (tab === 'approvals') {
    return (
      <PageShell title="审批中心">
        <NotConnectedState
          title="审批中心暂未接入"
          description="高风险发布预演、差异核对与人工审批队列尚未接入后端。"
          actionLabel="查看后台任务"
          onAction={() => state.setTab('tasks')}
        />
      </PageShell>
    );
  }

  const liveTasks = state.tasks.filter(
    (t) => t.status === 'paused_error' || t.status === 'running' || t.status === 'queued',
  ).length;

  const renderTaskDetail = (inMobileDrawer: boolean) => (
    <TaskRecoverySection
      task={activeTask}
      onCancelTask={state.handleCancelTask}
      inMobileDrawer={inMobileDrawer}
    />
  );

  return (
    <>
      <SplitWorkbench
        subbar={
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2.5">
              <h1 className="text-[17px] font-semibold text-[var(--sm-text)]">后台任务</h1>
              <Badge tone="accent">
                {state.tasks.length} 条任务 · {liveTasks} 进行中
              </Badge>
            </div>
          </div>
        }
        master={
          <OperationsListSection
            tab="tasks"
            approvals={[]}
            tasks={state.tasks}
            selectedApprovalId={undefined}
            selectedTaskId={activeTask?.id}
            onSelectApproval={() => {}}
            onSelectTask={(id) => state.handleSelectTask(id, window.innerWidth < 768)}
          />
        }
        detail={renderTaskDetail(false)}
      />

      <Drawer
        open={state.mobileDetailOpen}
        onClose={() => state.setMobileDetailOpen(false)}
        title={activeTask?.title ?? '后台任务详情'}
        subtitle={activeTask?.statusLabel}
      >
        <div className="-mx-4 -my-4">{renderTaskDetail(true)}</div>
      </Drawer>
    </>
  );
}
