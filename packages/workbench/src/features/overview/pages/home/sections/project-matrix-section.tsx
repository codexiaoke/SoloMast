import type { ProjectRecord } from '../../../../../core/workbench-store';
import { ProgressRing } from '../../../../../shared/components/charts/progress-charts';
import { AlertIcon, BranchIcon, TerminalIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill, Squircle } from '../../../../../shared/components/ui/badge';
import {
  SectionHeader,
  SegmentedControl,
  SurfaceCard,
} from '../../../../../shared/components/ui/surface-card';
import type { ProjectStageFilter } from '../use-home-page';

export interface ProjectMatrixSectionProps {
  projects: readonly ProjectRecord[];
  totalCount: number;
  activeCount: number;
  liveCount: number;
  stageFilter: ProjectStageFilter;
  onStageFilterChange: (next: ProjectStageFilter) => void;
  onSelectProject: (projectId: string) => void;
}

/** Elevated 2x2 project status matrix pairing signal squircles with live progress rings. */
export function ProjectMatrixSection({
  projects,
  totalCount,
  activeCount,
  liveCount,
  stageFilter,
  onStageFilterChange,
  onSelectProject,
}: ProjectMatrixSectionProps) {
  return (
    <div className="flex flex-col gap-3">
      <SectionHeader
        title="活跃项目矩阵"
        subtitle="一眼看清每个项目的交付阶段、活跃 Agent 与待核实同步差异"
        action={
          <SegmentedControl
            ariaLabel="按项目阶段筛选"
            value={stageFilter}
            onChange={onStageFilterChange}
            options={[
              { id: 'all', label: '全部', count: totalCount },
              { id: 'active', label: '推进中', count: activeCount },
              { id: 'live', label: '线上稳定', count: liveCount },
            ]}
          />
        }
      />

      <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2">
        {projects.map((project) => (
          <SurfaceCard
            key={project.id}
            padded={false}
            className="transition-colors hover:border-[var(--sm-border-hover)]"
          >
            <button
              type="button"
              onClick={() => onSelectProject(project.id)}
              className="flex h-full w-full cursor-pointer flex-col justify-between gap-3.5 p-4 text-left"
            >
              <div className="flex items-start justify-between gap-3">
                <div className="flex min-w-0 items-start gap-2.5">
                  <Squircle tone={project.tone} size="md">
                    {project.name.slice(0, 1)}
                  </Squircle>
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <h3 className="break-words text-[14px] font-semibold text-[var(--sm-text)]">
                        {project.name}
                      </h3>
                      <Badge tone={project.stageTone}>{project.stage}</Badge>
                    </div>
                    <p className="mt-1 line-clamp-2 text-[12px] leading-[1.45] text-[var(--sm-text-muted)]">
                      {project.goal}
                    </p>
                  </div>
                </div>
                <ProgressRing
                  value={project.progress}
                  tone={project.stageTone}
                  label={`${project.name} 完成率`}
                />
              </div>

              <div className="flex flex-wrap items-center gap-1.5">
                <PropPill icon={<TerminalIcon size={11} />} tone="neutral">
                  {project.agentName} · {project.agentDevice}
                </PropPill>
                <PropPill icon={<BranchIcon size={11} />} mono>
                  {project.branch}
                </PropPill>
                {project.syncWarning ? (
                  <PropPill icon={<AlertIcon size={11} />} tone="warn">
                    待核实同步
                  </PropPill>
                ) : null}
              </div>

              <div className="flex items-center justify-between gap-2 border-t border-[var(--sm-hairline)] pt-2.5 text-[11px] text-[var(--sm-text-muted)]">
                <span className="truncate">{project.hostSummary}</span>
                <span className="sm-mono shrink-0">
                  {project.doneTasks}/{project.totalTasks} 任务 · {project.updatedAt}
                </span>
              </div>
            </button>
          </SurfaceCard>
        ))}
      </div>
    </div>
  );
}
