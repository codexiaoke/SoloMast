import type { ExternalAgent, Project, ProjectMemory, ProjectSource } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';

import type { ProjectModuleKey, ProjectSpaceConfig } from '../../../../../core/project-space-types';
import type { ProjectRecord } from '../../../../../core/workbench-store';
import { useWorkspace } from '../../../../../core/workspace-context';
import { CommitActivityChart } from '../../../../../shared/components/charts/commit-activity-chart';
import { Badge, StatusDot } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { cn } from '../../../../../shared/lib/cn';
import { OverviewAgentsPanel } from './overview-agents-panel';
import { OverviewInspectorRail } from './overview-inspector-rail';
import { OverviewMilestonesPanel } from './overview-milestones-panel';

export interface OverviewSectionProps {
  project: ProjectRecord;
  apiProject: Project;
  goal: string;
  config: ProjectSpaceConfig;
  memories: readonly ProjectMemory[];
  sources: readonly ProjectSource[];
  authorizedAgents: readonly ExternalAgent[];
  onOpenEdit: () => void;
  onNavigateTab: (tab: ProjectModuleKey) => void;
}

/**
 * Full-bleed Project Overview without duplicate breadcrumb headers:
 * left frameless canvas (intro, active Agents, paired commit chart, milestones)
 * paired with a collapsible 272px right rail hosting environments, next step, sources, and decisions.
 */
export function OverviewSection({
  project,
  apiProject,
  goal,
  config,
  memories,
  sources,
  authorizedAgents,
  onOpenEdit,
  onNavigateTab,
}: OverviewSectionProps) {
  const { user, workspace, workspaces } = useWorkspace();
  const owner =
    user?.role === 'super_admin' &&
    workspaces.some((w) => w.id === workspace.id && w.role === 'owner');
  const [showInspector, setShowInspector] = useState(true);

  const primaryGitSource =
    sources.find((s) => s.kind === 'git_repo') ??
    config.localSources.find((s) => s.kind === 'git_repo');
  const repoLabel =
    primaryGitSource?.locator.replace(/^https?:\/\//, '') ||
    (apiProject.repoUrl
      ? apiProject.repoUrl.replace(/^https?:\/\//, '')
      : `${apiProject.slug}（未绑定仓库）`);
  const branchLabel = primaryGitSource?.branch || 'main';

  return (
    <div
      className={cn(
        'grid min-h-full grid-cols-1',
        showInspector && 'xl:grid-cols-[minmax(0,1fr)_272px]',
      )}
    >
      <div className="mx-auto w-full max-w-[860px] space-y-5 px-6 py-6 sm:px-8">
        <header className="space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex min-w-0 flex-wrap items-center gap-2.5">
              <h1 className="min-w-0 text-[22px] font-semibold leading-[1.3] text-[var(--sm-text)]">
                {project.name}
              </h1>
              <Badge tone={project.stageTone}>
                <StatusDot tone={project.stageTone} pulse={apiProject.stage === 'launched'} />
                {project.stage}
              </Badge>
            </div>
            <div className="flex shrink-0 flex-wrap items-center gap-2">
              {owner && (
                <Link
                  className="text-xs text-[var(--sm-text-muted)] hover:underline"
                  to="/infrastructure"
                  search={{ tab: 'topology', resource: apiProject.id }}
                >
                  资源拓扑
                </Link>
              )}
              <Button
                variant="secondary"
                size="sm"
                aria-pressed={showInspector}
                onClick={() => setShowInspector((prev) => !prev)}
              >
                {showInspector ? '收起侧栏' : '展开侧栏'}
              </Button>
              <Button variant="secondary" size="sm" onClick={onOpenEdit}>
                编辑项目
              </Button>
            </div>
          </div>

          <p className="max-w-[68ch] text-[14px] leading-[1.65] text-[var(--sm-text-muted)]">
            {goal}
          </p>
        </header>

        <OverviewAgentsPanel
          projectId={apiProject.id}
          authorizedAgents={authorizedAgents}
          onNavigateTab={onNavigateTab}
        />

        <CommitActivityChart
          seed={apiProject.id}
          repoLabel={repoLabel}
          branch={branchLabel}
          onManageSources={
            config.enabledModules.sources ? () => onNavigateTab('sources') : undefined
          }
        />

        <OverviewMilestonesPanel
          projectId={apiProject.id}
          iterationsEnabled={config.enabledModules.iterations}
        />
      </div>

      {showInspector ? (
        <OverviewInspectorRail
          projectId={apiProject.id}
          config={config}
          repoUrl={apiProject.repoUrl}
          apiSources={sources}
          memories={memories}
          onNavigateTab={onNavigateTab}
        />
      ) : null}
    </div>
  );
}
