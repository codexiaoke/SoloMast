import { SplitWorkbench } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { Drawer } from '../../../../shared/components/ui/dialog-shells';
import { OperationsListSection } from './sections/operations-list-section';
import { TaskRecoverySection } from './sections/task-recovery-section';
import { useOperationsPage } from './use-operations-page';

export interface OperationsCenterPageProps {
  initialSelectedId?: string;
}

/** Background task monitor backed by live River queue state. */
export function OperationsCenterPage({ initialSelectedId }: OperationsCenterPageProps) {
  const state = useOperationsPage(initialSelectedId);
  const { activeTask } = state;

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
            tasks={state.tasks}
            selectedTaskId={activeTask?.id}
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
