import type { ProjectRecord } from '../../../../../core/workbench-store';
import { Badge, Squircle } from '../../../../../shared/components/ui/badge';
import { SegmentedControl, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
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

/** Clean, scannable project grid highlighting project identity, stage, and one-line goal. */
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
    <section className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-[14px] font-semibold text-[var(--sm-text)]">我的项目</h2>
        <SegmentedControl
          ariaLabel="按项目阶段筛选"
          value={stageFilter}
          onChange={onStageFilterChange}
          options={[
            { id: 'all', label: '全部', count: totalCount },
            { id: 'active', label: '推进中', count: activeCount },
            { id: 'live', label: '已上线', count: liveCount },
          ]}
        />
      </div>

      <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
        {projects.map((project) => (
          <SurfaceCard
            key={project.id}
            padded={false}
            className="transition-colors hover:border-[var(--sm-border-hover)]"
          >
            <button
              type="button"
              onClick={() => onSelectProject(project.id)}
              className="flex h-full w-full cursor-pointer flex-col justify-between gap-4 p-4 text-left"
            >
              <div className="space-y-2">
                <div className="flex items-start justify-between gap-2">
                  <div className="flex min-w-0 items-center gap-2.5">
                    <Squircle tone={project.tone} size="sm">
                      {project.name.slice(0, 1)}
                    </Squircle>
                    <h3 className="truncate text-[14.5px] font-semibold text-[var(--sm-text)]">
                      {project.name}
                    </h3>
                  </div>
                  <Badge tone={project.stageTone} className="shrink-0">
                    {project.stage}
                  </Badge>
                </div>

                <p className="line-clamp-2 text-[12.5px] leading-[1.55] text-[var(--sm-text-muted)]">
                  {project.goal}
                </p>
              </div>

              <div className="flex items-center justify-between gap-3 text-[11.5px] text-[var(--sm-text-muted)]">
                <span className="truncate">{project.hostSummary}</span>
                <span className="sm-mono shrink-0">{project.updatedAt}</span>
              </div>
            </button>
          </SurfaceCard>
        ))}
      </div>
    </section>
  );
}
