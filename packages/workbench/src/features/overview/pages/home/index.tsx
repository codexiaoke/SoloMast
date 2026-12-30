import { PageShell } from '../../../../shared/components/layout/page-shell';
import { PreviewDataBanner } from '../../../../shared/components/ui/preview-banner';
import { ClusterTelemetrySection } from './sections/cluster-telemetry-section';
import { DecisionSpotlightSection } from './sections/decision-spotlight-section';
import { ProjectMatrixSection } from './sections/project-matrix-section';
import { TriageScheduleSection } from './sections/triage-schedule-section';
import { useHomePage } from './use-home-page';

/** Clean cross-project overview focusing on spotlight decisions, charts, and active projects. */
export function OverviewHomePage() {
  const {
    dashboard,
    health,
    chartTab,
    setChartTab,
    stageFilter,
    setStageFilter,
    filteredProjects,
    openApproval,
    openTaskRecovery,
    openProject,
    openTimelineEvent,
    openTimelineDay,
    handleToggleSchedule,
    handleReschedule,
  } = useHomePage();

  const data = dashboard.data;
  const allProjects = data?.projects ?? [];
  const primaryApproval = data?.pendingApprovals[0];
  const pausedTask = data?.pausedTasks[0];

  return (
    <PageShell title="概览">
      <PreviewDataBanner
        milestone="项目矩阵、后台任务、健康检查与 7 日活动频次已接真实 PostgreSQL"
        detail="设备延迟、发布审批与个人日程为 M2–M4 预览模块"
      />

      <DecisionSpotlightSection
        primaryApproval={primaryApproval}
        pendingCount={data?.pendingApprovals.length ?? 0}
        pausedTask={pausedTask}
        onInspectApproval={openApproval}
        onInspectPausedTask={openTaskRecovery}
      />

      <ClusterTelemetrySection
        chartTab={chartTab}
        onChartTabChange={setChartTab}
        devices={data?.devices ?? []}
        latencySeries={data?.latencySeries ?? []}
        dailyActivity={data?.dailyActivity ?? []}
        hostResources={data?.hostResources ?? []}
        panelHealth={health.data}
        healthLoading={health.isPending}
        onSelectAlertEvent={openTimelineEvent}
        onSelectActivityDay={openTimelineDay}
      />

      <ProjectMatrixSection
        projects={filteredProjects}
        totalCount={allProjects.length}
        activeCount={allProjects.filter((p) => p.stageGroup === 'active').length}
        liveCount={allProjects.filter((p) => p.stageGroup === 'live').length}
        stageFilter={stageFilter}
        onStageFilterChange={setStageFilter}
        onSelectProject={openProject}
      />

      <TriageScheduleSection
        pendingApprovals={data?.pendingApprovals ?? []}
        activeTasks={data?.activeTasks ?? []}
        schedule={data?.schedule ?? []}
        onInspectApproval={openApproval}
        onInspectTask={openTaskRecovery}
        onToggleSchedule={handleToggleSchedule}
        onReschedule={handleReschedule}
      />
    </PageShell>
  );
}
