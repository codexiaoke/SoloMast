import type { ProjectRecord } from '../../../../../core/workbench-store';
import { ProgressRing } from '../../../../../shared/components/charts/progress-charts';
import { AlertIcon, BranchIcon, TerminalIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill, Squircle } from '../../../../../shared/components/ui/badge';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';

export interface ProjectCardGridProps {
  projects: readonly ProjectRecord[];
  onSelectProject: (projectId: string) => void;
}

/** Interactive 2-column project card directory with signal squircles and progress rings. */
export function ProjectCardGrid({ projects, onSelectProject }: ProjectCardGridProps) {
  return (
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
                    <h2 className="text-[14px] font-semibold text-[var(--sm-text)]">
                      {project.name}
                    </h2>
                    <Badge tone={project.stageTone}>{project.stage}</Badge>
                  </div>
                  <p className="mt-1 line-clamp-2 text-[12px] leading-[1.5] text-[var(--sm-text-muted)]">
                    {project.goal}
                  </p>
                </div>
              </div>
              <ProgressRing
                value={project.progress}
                tone={project.stageTone}
                label={`${project.name} 完成度`}
              />
            </div>

            <div className="flex flex-wrap items-center gap-1.5">
              <PropPill icon={<TerminalIcon size={11} />}>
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
  );
}
