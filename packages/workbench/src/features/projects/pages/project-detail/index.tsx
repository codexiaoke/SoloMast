import type { ProjectStage } from '@solomast/api-client';

import { PROJECT_STAGE_OPTIONS } from '../../../../core/project-adapter';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { DetailPanelSkeleton } from '../../../../shared/components/ui/skeleton';
import { EmptyState, SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { HandoverSection } from './sections/handover-section';
import { type ProjectDetailTab, useProjectDetailPage } from './use-project-detail-page';

export interface ProjectDetailPageProps {
  projectId: string;
  initialTab?: ProjectDetailTab;
}

/** Focused project detail page leading with project name, stage control, and persisted handover memories. */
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

  return (
    <PageShell
      title={project.name}
      description={project.goal}
      actions={
        <PopoverSelect
          ariaLabel="切换项目交付阶段"
          prefixLabel="阶段"
          compact
          value={apiProject.stage}
          options={PROJECT_STAGE_OPTIONS}
          onChange={(next) => state.handleStageChange(next as ProjectStage)}
        />
      }
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <SegmentedControl
          ariaLabel="切换项目详情模块"
          value={state.tab}
          onChange={state.setTab}
          options={[
            { id: 'handover', label: '交接与记忆', count: state.memories.length },
            { id: 'tasks', label: '任务清单' },
            { id: 'agents', label: 'Agent 权限' },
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
      ) : (
        <NotConnectedState
          title={
            state.tab === 'tasks'
              ? '项目任务清单暂未接入'
              : state.tab === 'agents'
                ? '项目 Agent 权限暂未接入'
                : '部署与环境暂未接入'
          }
          description="该子模块尚未接入后端，当前可使用「交接与记忆」记录项目进展与架构决策。"
          actionLabel="返回交接与记忆"
          onAction={() => state.setTab('handover')}
        />
      )}
    </PageShell>
  );
}
