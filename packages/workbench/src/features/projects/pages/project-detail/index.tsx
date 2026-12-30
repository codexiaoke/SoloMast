import { ProgressRing } from '../../../../shared/components/charts/progress-charts';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge, Squircle } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import {
  EmptyState,
  PropertyStrip,
  SegmentedControl,
} from '../../../../shared/components/ui/surface-card';
import { PreflightDialog } from './dialogs/preflight-dialog';
import { AgentsPanel, EnvsPanel } from './sections/agents-envs-section';
import { HandoverSection } from './sections/handover-section';
import { TasksSection } from './sections/tasks-section';
import { type ProjectDetailTab, useProjectDetailPage } from './use-project-detail-page';

export interface ProjectDetailPageProps {
  projectId: string;
  initialTab?: ProjectDetailTab;
}

/** Project detail workbench unifying handover context, task flow, Agent scopes, and deployment envs. */
export function ProjectDetailPage({ projectId, initialTab = 'handover' }: ProjectDetailPageProps) {
  const {
    project,
    hostResources,
    tab,
    setTab,
    preflightOpen,
    setPreflightOpen,
    handleSaveHandover,
    handleCycleTask,
    handleRescheduleTask,
    handleRevokeAgent,
    handleRestoreAgent,
    handleUpdateEnv,
    handleSubmitPreflight,
    openApproval,
  } = useProjectDetailPage(projectId, initialTab);

  if (!project) {
    return (
      <PageShell title="未找到项目">
        <EmptyState title="项目不存在" description="请从左侧栏选择有效项目或返回跨项目总览。" />
      </PageShell>
    );
  }

  return (
    <>
      <PageShell
        eyebrow={`${project.id} · ${project.repo}`}
        title={project.name}
        description={project.goal}
        actions={
          <>
            <Squircle tone={project.tone} size="md">
              {project.name.slice(0, 1)}
            </Squircle>
            <ProgressRing
              value={project.progress}
              tone={project.stageTone}
              size={38}
              label={`${project.name} 进度`}
            />
            <Badge tone={project.stageTone}>{project.stage}</Badge>
            <Button variant="primary" size="md" onClick={() => setPreflightOpen(true)}>
              发起发布预演
            </Button>
          </>
        }
      >
        <PropertyStrip
          items={[
            { label: '当前分支', value: project.branch, mono: true },
            { label: '活跃 Agent', value: `${project.agentName} · ${project.agentDevice}` },
            { label: '运行宿主', value: project.hostSummary },
            { label: '任务完成', value: `${project.doneTasks}/${project.totalTasks}`, mono: true },
            { label: '最近同步', value: project.updatedAt },
          ]}
        />

        <div className="flex flex-wrap items-center justify-between gap-2">
          <SegmentedControl
            ariaLabel="切换项目详情模块"
            value={tab}
            onChange={setTab}
            options={[
              { id: 'handover', label: '接手摘要' },
              { id: 'tasks', label: '任务清单', count: project.tasks.length },
              { id: 'agents', label: 'Agent 权限', count: project.agents.length },
              { id: 'envs', label: '部署与环境', count: project.envs.length },
            ]}
          />
        </div>

        {tab === 'handover' ? (
          <HandoverSection
            project={project}
            onSaveNote={handleSaveHandover}
            onOpenApproval={openApproval}
          />
        ) : null}

        {tab === 'tasks' ? (
          <TasksSection
            tasks={project.tasks}
            onCycleStatus={handleCycleTask}
            onReschedule={handleRescheduleTask}
          />
        ) : null}

        {tab === 'agents' ? (
          <AgentsPanel
            agents={project.agents}
            onRevoke={handleRevokeAgent}
            onRestore={handleRestoreAgent}
          />
        ) : null}

        {tab === 'envs' ? (
          <EnvsPanel
            envs={project.envs}
            hostResources={hostResources}
            onUpdateEnv={handleUpdateEnv}
          />
        ) : null}
      </PageShell>

      <PreflightDialog
        open={preflightOpen}
        project={project}
        onClose={() => setPreflightOpen(false)}
        onSubmit={handleSubmitPreflight}
      />
    </>
  );
}
