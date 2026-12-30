import { SplitWorkbench } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { Drawer } from '../../../../shared/components/ui/dialog-shells';
import { ApprovalDetailSection } from './sections/approval-detail-section';
import { OperationsListSection } from './sections/operations-list-section';
import { TaskRecoverySection } from './sections/task-recovery-section';
import { type OperationsTab, useOperationsPage } from './use-operations-page';

export interface OperationsCenterPageProps {
  initialTab?: OperationsTab;
  initialSelectedId?: string;
}

/** Focused Approvals or Background Tasks split workbench controlled cleanly via L2 sidebar. */
export function OperationsCenterPage({
  initialTab = 'approvals',
  initialSelectedId,
}: OperationsCenterPageProps) {
  const state = useOperationsPage(initialTab, initialSelectedId);
  const { tab, activeApproval, activeTask } = state;
  const pendingApprovals = state.approvals.filter((a) => a.status === 'pending').length;
  const liveTasks = state.tasks.filter(
    (t) => t.status === 'paused_error' || t.status === 'running' || t.status === 'queued',
  ).length;

  const renderDetail = (inMobileDrawer: boolean) =>
    tab === 'approvals' ? (
      <ApprovalDetailSection
        approval={activeApproval}
        totpCode={state.totpCode}
        totpError={state.totpError}
        onTotpChange={state.setTotpCode}
        onApprove={state.handleApprove}
        onReject={state.handleReject}
        inMobileDrawer={inMobileDrawer}
      />
    ) : (
      <TaskRecoverySection
        task={activeTask}
        hostResources={state.hostResources}
        onRecheckDns={state.handleRecheckDns}
        onResumeTask={state.handleResumeTask}
        onCancelTask={state.handleCancelTask}
        inMobileDrawer={inMobileDrawer}
      />
    );

  const mobileFooter =
    tab === 'approvals' && activeApproval?.status === 'pending' ? (
      <>
        <Button
          variant="danger-outline"
          size="lg"
          onClick={() => state.handleReject(activeApproval.id)}
        >
          拒绝
        </Button>
        <Button
          variant="primary"
          size="lg"
          onClick={() => state.handleApprove(activeApproval.id, activeApproval.risk === 'high')}
        >
          {activeApproval.risk === 'high' ? '核验并批准' : '批准执行'}
        </Button>
      </>
    ) : undefined;

  return (
    <>
      <SplitWorkbench
        subbar={
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2.5">
              <h1 className="text-[17px] font-semibold text-[var(--sm-text)]">
                {tab === 'approvals' ? '审批中心' : '后台任务'}
              </h1>
              <Badge tone={tab === 'approvals' ? 'warn' : 'accent'}>
                {tab === 'approvals' ? `${pendingApprovals} 待确认` : `${liveTasks} 活跃`}
              </Badge>
            </div>
          </div>
        }
        master={
          <OperationsListSection
            tab={tab}
            approvals={state.approvals}
            tasks={state.tasks}
            selectedApprovalId={activeApproval?.id}
            selectedTaskId={activeTask?.id}
            onSelectApproval={(id) => state.handleSelectApproval(id, window.innerWidth < 768)}
            onSelectTask={(id) => state.handleSelectTask(id, window.innerWidth < 768)}
          />
        }
        detail={renderDetail(false)}
      />

      <Drawer
        open={state.mobileDetailOpen}
        onClose={() => state.setMobileDetailOpen(false)}
        title={
          tab === 'approvals'
            ? (activeApproval?.title ?? '审批详情')
            : (activeTask?.title ?? '任务恢复台')
        }
        subtitle={tab === 'approvals' ? activeApproval?.env : activeTask?.statusLabel}
        footer={mobileFooter}
      >
        <div className="-mx-4 -my-4">{renderDetail(true)}</div>
      </Drawer>
    </>
  );
}
