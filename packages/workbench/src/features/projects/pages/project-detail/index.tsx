import type { ProjectStage } from '@solomast/api-client';

import { PROJECT_STAGE_OPTIONS } from '../../../../core/project-adapter';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { DetailPanelSkeleton } from '../../../../shared/components/ui/skeleton';
import { EmptyState, SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { EditProjectDialog } from './dialogs/edit-project-dialog';
import { HandoverSection } from './sections/handover-section';
import { ProjectAgentsSection } from './sections/project-agents-section';
import { TasksSection } from './sections/tasks-section';
import { type ProjectDetailTab, useProjectDetailPage } from './use-project-detail-page';

export interface ProjectDetailPageProps {
  projectId: string;
  initialTab?: ProjectDetailTab;
}

/** Focused project detail workbench with live handover memories, project tasks, and source bindings. */
export function ProjectDetailPage({ projectId, initialTab = 'handover' }: ProjectDetailPageProps) {
  const state = useProjectDetailPage(projectId, initialTab);

  if (state.loadingProject) {
    return (
      <PageShell title="项目详情">
        <DetailPanelSkeleton />
      </PageShell>
    );
  }

  if (!state.project || !state.apiProject) {
    return (
      <PageShell title="未找到项目">
        <EmptyState title="项目不存在" description="请从「全部项目」或左侧栏选择有效项目。" />
      </PageShell>
    );
  }

  const { project, apiProject } = state;
  const authorizedAgentCount = state.externalAgents.filter(
    (a) => a.allProjects || a.grants.some((g) => g.projectId === projectId),
  ).length;

  return (
    <PageShell
      title={project.name}
      description={project.goal}
      actions={
        <>
          <Button variant="secondary" size="sm" onClick={() => state.setEditOpen(true)}>
            编辑
          </Button>
          <PopoverSelect
            ariaLabel="切换项目交付阶段"
            prefixLabel="阶段"
            compact
            value={apiProject.stage}
            options={PROJECT_STAGE_OPTIONS}
            onChange={(next) => state.handleStageChange(next as ProjectStage)}
          />
        </>
      }
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <SegmentedControl
          ariaLabel="切换项目详情模块"
          value={state.tab}
          onChange={state.setTab}
          options={[
            { id: 'handover', label: '交接与记忆', count: state.memories.length },
            { id: 'tasks', label: '任务清单', count: state.tasks.length },
            { id: 'agents', label: 'Agent 权限', count: authorizedAgentCount },
            { id: 'envs', label: '部署与环境' },
          ]}
        />
        <div className="flex flex-wrap items-center gap-2 text-[12px] text-[var(--sm-text-muted)]">
          {apiProject.repoUrl ? (
            <a
              href={apiProject.repoUrl}
              target="_blank"
              rel="noreferrer"
              className="truncate hover:text-[var(--sm-text)] hover:underline"
            >
              {apiProject.repoUrl.replace(/^https?:\/\//, '')}
            </a>
          ) : (
            <span>未绑定仓库</span>
          )}
          {state.sources.length > 0 ? (
            <>
              <span>·</span>
              <span>已关联 {state.sources.length} 个来源</span>
            </>
          ) : null}
          <span>·</span>
          <span className="sm-mono">{project.updatedAt}</span>
        </div>
      </div>

      {state.tab === 'handover' ? (
        <HandoverSection
          project={project}
          memories={state.memories}
          loadingMemories={state.loadingMemories}
          savingMemory={state.savingMemory}
          onAddMemory={state.handleAddMemory}
        />
      ) : state.tab === 'tasks' ? (
        <TasksSection
          tasks={state.tasks}
          loading={state.loadingTasks}
          creating={state.creatingTask}
          onCreateTask={state.handleCreateTask}
          onToggleDone={state.handleToggleTaskDone}
          onChangeStatus={state.handleChangeTaskStatus}
          onChangePriority={state.handleChangeTaskPriority}
          onChangeDueDate={state.handleChangeTaskDueDate}
          onDeleteTask={state.handleDeleteTask}
        />
      ) : state.tab === 'agents' ? (
        <ProjectAgentsSection
          projectId={projectId}
          agents={state.externalAgents}
          loading={state.loadingAgents}
          savingGrant={state.savingAgentGrant}
          onUpsertGrant={state.handleUpsertAgentGrant}
          onRemoveGrant={state.handleRemoveAgentGrant}
          onOpenAgentCenter={state.handleOpenAgentCenter}
        />
      ) : (
        <NotConnectedState
          title="部署与环境暂未接入"
          description="该子模块将在后续里程碑接入，当前可使用「交接与记忆」「任务清单」与「Agent 权限」。"
          actionLabel="前往任务清单"
          onAction={() => state.setTab('tasks')}
        />
      )}

      <EditProjectDialog
        open={state.editOpen}
        project={apiProject}
        submitting={state.updatingProject}
        onClose={() => state.setEditOpen(false)}
        onSubmit={state.handleUpdateProject}
      />
    </PageShell>
  );
}
