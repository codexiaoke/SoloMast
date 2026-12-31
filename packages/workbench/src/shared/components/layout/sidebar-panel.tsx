import { useDesktopBridge } from '../../../core/desktop-context';
import type { ProjectModuleKey } from '../../../core/project-space-types';
import type {
  GitHostSidebarStatus,
  RepoModuleKey,
  RepoSidebarItem,
} from '../../../core/repo-space-types';
import type { DeviceNode, ProjectRecord } from '../../../core/workbench-store';
import { cn } from '../../lib/cn';
import { ChevronIcon, PlusIcon } from '../icons/glyphs';
import { Squircle, StatusDot } from '../ui/badge';
import { IconButton } from '../ui/button';
import { HostSwitcher } from './host-switcher';
import { buildPrimaryPillars, type PrimaryDomainId } from './navigation-rails';
import { ProjectContextSidebar } from './project-context-sidebar';
import { GitHostFooter, RecentRepos, RepoContextSidebar } from './repo-context-sidebar';
import { getDomainSidebarItems } from './sidebar-config';
import { type SwitcherWorkspaceItem, WorkspaceSwitcher } from './workspace-switcher';

export interface SidebarPanelProps {
  workspaceName: string;
  workspaces?: readonly SwitcherWorkspaceItem[];
  activeWorkspaceId?: string;
  onSwitchWorkspace?: (workspaceId: string) => void;
  activeDomain: PrimaryDomainId;
  activeKey: string;
  activeRepoId?: string;
  activeRepoTab?: RepoModuleKey;
  repos: readonly RepoSidebarItem[];
  gitHost?: GitHostSidebarStatus;
  activeProjectId?: string;
  activeProjectTab?: ProjectModuleKey;
  pausedTaskCount: number;
  projects: readonly ProjectRecord[];
  devices: readonly DeviceNode[];
  onSelectDomain: (domain: PrimaryDomainId) => void;
  onNavigate: (to: string) => void;
  onCollapse?: () => void;
  showDomainSwitcher?: boolean;
  /** Hides the redundant L2 domain title row when DesktopAppShell renders it in the top bar. */
  hideDomainHeader?: boolean;
}

/** Compact Linear-proportioned contextual L2 sidebar with concise menu names and node switcher. */
export function SidebarPanel({
  workspaceName,
  workspaces = [],
  activeWorkspaceId = '',
  onSwitchWorkspace,
  activeDomain,
  activeKey,
  activeRepoId,
  activeRepoTab,
  repos,
  gitHost,
  activeProjectId,
  activeProjectTab = 'overview',
  pausedTaskCount,
  projects,
  devices,
  onSelectDomain,
  onNavigate,
  onCollapse,
  showDomainSwitcher = false,
  hideDomainHeader = false,
}: SidebarPanelProps) {
  const desktop = useDesktopBridge();
  const activeProject = activeProjectId
    ? projects.find((item) => item.id === activeProjectId)
    : undefined;

  if (activeProject && !showDomainSwitcher) {
    return (
      <ProjectContextSidebar
        project={activeProject}
        projects={projects}
        activeTab={activeProjectTab}
        onNavigate={onNavigate}
        onCollapse={onCollapse}
      />
    );
  }

  const { top, settings } = buildPrimaryPillars(pausedTaskCount);
  const allPillars = [...top, settings];
  const currentPillar = allPillars.find((p) => p.id === activeDomain) ?? top[0];
  const items = getDomainSidebarItems(activeDomain, pausedTaskCount, Boolean(desktop));
  return (
    <div className="flex h-full min-h-0 flex-col bg-[var(--sm-bg-sidebar)] text-[var(--sm-text)]">
      {showDomainSwitcher ? (
        <div className="grid shrink-0 grid-cols-3 gap-1 border-b border-[var(--sm-hairline)] p-2">
          {allPillars.map((pillar) => {
            const active = pillar.id === activeDomain;
            return (
              <button
                key={pillar.id}
                type="button"
                aria-pressed={active}
                onClick={() => onSelectDomain(pillar.id)}
                className={cn(
                  'min-h-[28px] cursor-pointer rounded-[6px] text-[11px] font-medium transition-colors',
                  active
                    ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                    : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)]',
                )}
              >
                {pillar.label}
              </button>
            );
          })}
        </div>
      ) : null}

      {activeDomain === 'repos' && activeRepoId ? (
        <RepoContextSidebar
          key={activeRepoId}
          id={activeRepoId}
          repos={repos}
          activeTab={activeRepoTab ?? 'code'}
          onNavigate={onNavigate}
          onCollapse={onCollapse}
        />
      ) : (
        <>
          {!hideDomainHeader ? (
            <div className="flex h-[46px] shrink-0 items-center justify-between gap-2 border-b border-[var(--sm-hairline)] px-3">
              <span className="truncate text-[13px] font-semibold text-[var(--sm-text)]">
                {currentPillar?.title ?? '工作台'}
              </span>
              {onCollapse ? (
                <IconButton label="收起侧边栏" size="sm" onClick={onCollapse}>
                  <ChevronIcon direction="left" size={13} />
                </IconButton>
              ) : null}
            </div>
          ) : null}

          {workspaces.length > 0 && onSwitchWorkspace ? (
            <WorkspaceSwitcher
              workspaces={workspaces}
              activeWorkspaceId={activeWorkspaceId}
              fallbackName={workspaceName}
              onSwitchWorkspace={onSwitchWorkspace}
              onManageTeams={() => onNavigate('/settings?tab=team')}
            />
          ) : null}

          <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-2 py-2.5">
            {activeProject && showDomainSwitcher ? (
              <div className="border-b border-[var(--sm-hairline)] pb-3">
                <ProjectContextSidebar
                  project={activeProject}
                  projects={projects}
                  activeTab={activeProjectTab}
                  onNavigate={onNavigate}
                />
              </div>
            ) : null}
            <nav aria-label={currentPillar?.title ?? '二级菜单'} className="space-y-0.5">
              {items.map((item) => {
                const Icon = item.icon;
                const selected = activeKey === item.key;
                return (
                  <button
                    key={item.key}
                    type="button"
                    aria-current={selected ? 'page' : undefined}
                    onClick={() => onNavigate(item.to)}
                    className={cn(
                      'sm-pressable flex min-h-[30px] w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--sm-radius-md)] px-2.5 text-[12.5px] font-medium',
                      selected
                        ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)] shadow-[var(--sm-rim-top)]'
                        : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                    )}
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <Icon size={14} className="shrink-0" />
                      <span className="truncate">{item.label}</span>
                    </span>
                    {item.unconnected ? (
                      <span className="shrink-0 rounded bg-[var(--sm-bg-well)] px-1.5 py-0.5 text-[10px] font-normal text-[var(--sm-text-muted)] opacity-75">
                        未接入
                      </span>
                    ) : item.badge !== undefined && item.badge > 0 ? (
                      <span
                        className={cn(
                          'sm-mono inline-flex h-[18px] min-w-[18px] items-center justify-center rounded-full px-1 text-[10px] font-semibold',
                          item.badgeTone === 'alert'
                            ? 'bg-[var(--sm-badge-alert-bg)] text-[var(--sm-badge-alert-fg)]'
                            : 'bg-[var(--sm-bg-pill)] text-[var(--sm-text-muted)]',
                        )}
                      >
                        {item.badge}
                      </span>
                    ) : null}
                  </button>
                );
              })}
            </nav>

            {activeDomain === 'repos' && <RecentRepos repos={repos} onNavigate={onNavigate} />}
            {activeDomain === 'projects' ? (
              <div className="border-t border-[var(--sm-hairline)] pt-2.5">
                <div className="mb-1 flex items-center justify-between px-2.5">
                  <span className="text-[10.5px] font-semibold uppercase tracking-[0.06em] text-[var(--sm-text-muted)]">
                    活跃项目
                  </span>
                  <button
                    type="button"
                    aria-label="接入已有项目"
                    onClick={() => onNavigate('/projects/import')}
                    className="inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]"
                  >
                    <PlusIcon size={12} />
                  </button>
                </div>
                <div className="space-y-0.5">
                  {projects.map((project) => {
                    const selected = activeKey === `project:${project.id}`;
                    return (
                      <button
                        key={project.id}
                        type="button"
                        aria-current={selected ? 'page' : undefined}
                        onClick={() => onNavigate(`/projects/${project.id}`)}
                        className={cn(
                          'sm-pressable flex min-h-[28px] w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--sm-radius-md)] px-2 text-left text-[12px]',
                          selected
                            ? 'bg-[var(--sm-bg-selected)] font-medium text-[var(--sm-text)]'
                            : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                        )}
                      >
                        <span className="flex min-w-0 items-center gap-2">
                          <Squircle tone={project.tone} size="sm">
                            {project.name.slice(0, 1)}
                          </Squircle>
                          <span className="truncate">{project.name}</span>
                        </span>
                        <StatusDot
                          tone={
                            project.stageTone === 'warn'
                              ? 'warn'
                              : project.stageTone === 'ok'
                                ? 'ok'
                                : 'accent'
                          }
                        />
                      </button>
                    );
                  })}
                </div>
              </div>
            ) : null}
          </div>

          {activeDomain === 'repos' ? (
            <GitHostFooter status={gitHost} onNavigate={onNavigate} />
          ) : (
            <HostSwitcher devices={devices} onNavigate={onNavigate} />
          )}
        </>
      )}
    </div>
  );
}
