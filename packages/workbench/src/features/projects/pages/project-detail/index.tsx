import type { ProjectStage } from '@solomast/api-client';

import { PROJECT_STAGE_OPTIONS } from '../../../../core/project-adapter';
import { ProgressRing } from '../../../../shared/components/charts/progress-charts';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge, Squircle } from '../../../../shared/components/ui/badge';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { DetailPanelSkeleton } from '../../../../shared/components/ui/skeleton';
import {
  EmptyState,
  PropertyStrip,
  SegmentedControl,
} from '../../../../shared/components/ui/surface-card';
import { HandoverSection } from './sections/handover-section';
import { type ProjectDetailTab, useProjectDetailPage } from './use-project-detail-page';

export interface ProjectDetailPageProps {
  projectId: string;
  initialTab?: ProjectDetailTab;
}

/** Real PostgreSQL project detail workbench with persisted handover memories and stage transitions. */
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
      eyebrow={`${apiProject.id} · ${apiProject.slug}`}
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
            size={36}
            label={`${project.name} 阶段`}
          />
          <PopoverSelect
            ariaLabel="切换项目交付阶段"
            prefixLabel="阶段"
            compact
            value={apiProject.stage}
            options={PROJECT_STAGE_OPTIONS}
            onChange={(next) => state.handleStageChange(next as ProjectStage)}
          />
          <Badge tone={project.stageTone}>{project.stage}</Badge>
        </>
      }
    >
      <PropertyStrip
        items={[
          { label: '项目 Slug', value: apiProject.slug, mono: true },
          { label: '可见范围', value: apiProject.visibility },
          { label: '仓库地址', value: apiProject.repoUrl || '暂未绑定' },
          { label: '持久化记忆', value: `${state.memories.length} 条`, mono: true },
          { label: '最近更新', value: project.updatedAt },
        ]}
      />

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
