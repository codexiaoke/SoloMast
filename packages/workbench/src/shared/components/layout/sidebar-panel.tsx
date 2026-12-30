import { useState } from 'react';

import type { ProjectModuleKey } from '../../../core/project-space-types';
import type { DeviceNode, ProjectRecord } from '../../../core/workbench-store';
import { cn } from '../../lib/cn';
import { ChevronIcon, PlusIcon, ServerIcon } from '../icons/glyphs';
import { Squircle, StatusDot } from '../ui/badge';
import { IconButton } from '../ui/button';
import { buildPrimaryPillars, type PrimaryDomainId } from './navigation-rails';
import { ProjectContextSidebar } from './project-context-sidebar';
import { getDomainSidebarItems } from './sidebar-config';

export interface SidebarPanelProps {
  workspaceName: string;
  activeDomain: PrimaryDomainId;
  activeKey: string;
  activeProjectId?: string;
  activeProjectTab?: ProjectModuleKey;
  pendingApprovalCount: number;
  pausedTaskCount: number;
  projects: readonly ProjectRecord[];
  devices: readonly DeviceNode[];
  onSelectDomain: (domain: PrimaryDomainId) => void;
  onNavigate: (to: string) => void;
  onCollapse?: () => void;
  showDomainSwitcher?: boolean;
}

/** Compact Linear-proportioned contextual L2 sidebar with concise menu names and node switcher. */
export function SidebarPanel({
  activeDomain,
  activeKey,
  activeProjectId,
  activeProjectTab = 'overview',
  pendingApprovalCount,
  pausedTaskCount,
  projects,
  devices,
  onSelectDomain,
  onNavigate,
  onCollapse,
  showDomainSwitcher = false,
}: SidebarPanelProps) {
  const [activeHostId, setActiveHostId] = useState(devices[0]?.id ?? '');
  const [hostMenuOpen, setHostMenuOpen] = useState(false);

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

  const { top, settings } = buildPrimaryPillars(pendingApprovalCount + pausedTaskCount);
  const allPillars = [...top, settings];
  const currentPillar = allPillars.find((p) => p.id === activeDomain) ?? top[0];
  const items = getDomainSidebarItems(activeDomain, pendingApprovalCount, pausedTaskCount);
  const activeHost = devices.find((d) => d.id === activeHostId) ?? devices[0];

  return (
    <div className="flex h-full min-h-0 flex-col bg-[var(--sm-bg-sidebar)] text-[var(--sm-text)]">
      {showDomainSwitcher ? (
        <div className="grid shrink-0 grid-cols-5 gap-1 border-b border-[var(--sm-hairline)] p-2">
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

      <div className="relative shrink-0 border-t border-[var(--sm-hairline)] p-2">
        {devices.length === 0 ? (
          <div className="flex min-h-[30px] items-center justify-between gap-2 px-2 text-[11.5px] text-[var(--sm-text-muted)]">
            <span className="flex min-w-0 items-center gap-2">
              <ServerIcon size={13.5} className="shrink-0 opacity-70" />
              <span className="truncate">主机节点</span>
            </span>
            <span className="text-[10.5px] opacity-75">未接入</span>
          </div>
        ) : (
          <>
            {hostMenuOpen ? (
              <div className="absolute inset-x-2 bottom-[calc(100%+6px)] z-40 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-elevated)] p-1 shadow-[var(--sm-shadow-dialog)]">
                {devices.map((device) => {
                  const selected = device.id === activeHost?.id;
                  return (
                    <button
                      key={device.id}
                      type="button"
                      onClick={() => {
                        setActiveHostId(device.id);
                        onNavigate(`/devices?host=${device.id}`);
                        setHostMenuOpen(false);
                      }}
                      className={cn(
                        'flex min-h-[30px] w-full cursor-pointer items-center justify-between gap-2 rounded-[6px] px-2 text-left text-[11.5px]',
                        selected
                          ? 'bg-[var(--sm-bg-selected)] font-medium text-[var(--sm-text)]'
                          : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                      )}
                    >
                      <span className="flex min-w-0 items-center gap-1.5">
                        <StatusDot
                          tone={
                            device.status === 'online'
                              ? 'ok'
                              : device.status === 'warn'
                                ? 'warn'
                                : 'neutral'
                          }
                        />
                        <span className="truncate">{device.name}</span>
                      </span>
                      <span className="sm-mono shrink-0 text-[10px]">{device.cpuLabel}</span>
                    </button>
                  );
                })}
              </div>
            ) : null}

            <button
              type="button"
              onClick={() => setHostMenuOpen((prev) => !prev)}
              className="flex min-h-[30px] w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--sm-radius-md)] px-2 text-[12px] font-medium text-[var(--sm-text)] hover:bg-[var(--sm-bg-hover)]"
            >
              <span className="flex min-w-0 items-center gap-2">
                <ServerIcon size={13.5} className="shrink-0 text-[var(--sm-text-muted)]" />
                <span className="truncate">{activeHost?.name ?? '主节点'}</span>
              </span>
              <span className="inline-flex items-center gap-1.5">
                <StatusDot
                  tone={
                    activeHost?.status === 'online'
                      ? 'ok'
                      : activeHost?.status === 'warn'
                        ? 'warn'
                        : 'neutral'
                  }
                  pulse={activeHost?.status === 'online'}
                />
                <ChevronIcon direction="down" size={11} className="text-[var(--sm-text-muted)]" />
              </span>
            </button>
          </>
        )}
      </div>
    </div>
  );
}
