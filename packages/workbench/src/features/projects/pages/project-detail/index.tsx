import type { ProjectStage } from '@solomast/api-client';

import { PROJECT_STAGE_OPTIONS } from '../../../../core/project-adapter';
import { ProgressRing } from '../../../../shared/components/charts/progress-charts';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge, Squircle } from '../../../../shared/components/ui/badge';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { PreviewDataBanner } from '../../../../shared/components/ui/preview-banner';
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
      <PageShell title="加载项目…">
        <p className="py-8 text-center text-[12.5px] text-[var(--sm-text-muted)]">
          正在从 PostgreSQL 读取项目档案与历史记忆…
        </p>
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
          { id: 'tasks', label: '任务清单（M4）' },
          { id: 'agents', label: 'Agent 权限（M4）' },
          { id: 'envs', label: '部署与环境（M3）' },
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
        <div className="space-y-3">
          <PreviewDataBanner
            milestone="项目子任务、外部 MCP Agent 凭证与主机环境编排将在 M3–M4（B8–B13）接入后端"
            detail="当前「交接与记忆」和阶段流转已完整持久化至 PostgreSQL 17"
          />
          <EmptyState
            title="该模块尚未接入后端"
            description="你可以先在「交接与记忆」记录项目上下文、架构决策（ADR）并查看想法池带入的调研报告。"
          />
        </div>
      )}
    </PageShell>
  );
}
