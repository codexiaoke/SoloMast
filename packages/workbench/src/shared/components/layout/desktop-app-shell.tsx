import type { ReactNode } from 'react';

import type { ProjectModuleKey } from '../../../core/project-space-types';
import type {
  GitHostSidebarStatus,
  RepoModuleKey,
  RepoSidebarItem,
} from '../../../core/repo-space-types';
import type { DeviceNode, ProjectRecord } from '../../../core/workbench-store';
import { REFRESH_MODE_OPTIONS, type RefreshMode } from '../../hooks/use-refresh-mode';
import { cn } from '../../lib/cn';
import { ChevronIcon, MenuIcon, SearchIcon } from '../icons/glyphs';
import { KbdKey } from '../ui/badge';
import { IconButton } from '../ui/button';
import { Drawer, ToastViewport } from '../ui/dialog-shells';
import { PopoverSelect } from '../ui/popover-select';
import { TopProgressBar } from '../ui/skeleton';
import { type CommandItem, CommandPalette } from './command-palette';
import { ActivityRail, buildPrimaryPillars, type PrimaryDomainId } from './navigation-rails';
import { SidebarPanel } from './sidebar-panel';
import type { SwitcherWorkspaceItem } from './workspace-switcher';

export interface DesktopAppShellProps {
  workspaceName: string;
  workspaceVersion: string;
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
  topbarTitle: string;
  topbarSubtitle?: string;
  topbarExtra?: ReactNode;
  pausedTaskCount: number;
  projects: readonly ProjectRecord[];
  devices: readonly DeviceNode[];
  commandItems: readonly CommandItem[];
  alertTotal: number;
  theme: 'dark' | 'light';
  mode: RefreshMode;
  fetchingCount: number;
  sidebarCollapsed: boolean;
  mobileNavOpen: boolean;
  paletteOpen: boolean;
  onSetMode: (mode: RefreshMode) => void;
  onToggleTheme: () => void;
  onSetSidebarCollapsed: (collapsed: boolean) => void;
  onSetMobileNavOpen: (open: boolean) => void;
  onSetPaletteOpen: (open: boolean) => void;
  onSelectDomain: (domain: PrimaryDomainId) => void;
  onNavigate: (to: string) => void;
  onOpenSecurityLogin: () => void;
  children: ReactNode;
}

/**
 * Dedicated borderless desktop shell with one unified 44px top bar spanning
 * seamlessly above the 52px L1 rail so macOS traffic lights never cross dividers
 * in either expanded or collapsed sidebar states.
 */
export function DesktopAppShell({
  workspaceName,
  workspaceVersion,
  workspaces,
  activeWorkspaceId,
  onSwitchWorkspace,
  activeDomain,
  activeKey,
  activeRepoId,
  activeRepoTab,
  repos,
  gitHost,
  activeProjectId,
  activeProjectTab,
  topbarTitle,
  topbarSubtitle,
  topbarExtra,
  pausedTaskCount,
  projects,
  devices,
  commandItems,
  alertTotal,
  theme,
  mode,
  fetchingCount,
  sidebarCollapsed,
  mobileNavOpen,
  paletteOpen,
  onSetMode,
  onToggleTheme,
  onSetSidebarCollapsed,
  onSetMobileNavOpen,
  onSetPaletteOpen,
  onSelectDomain,
  onNavigate,
  onOpenSecurityLogin,
  children,
}: DesktopAppShellProps) {
  const { top, settings } = buildPrimaryPillars(pausedTaskCount);
  const currentDomainTitle =
    [...top, settings].find((pillar) => pillar.id === activeDomain)?.title ?? '工作台';

  return (
    <div className="flex h-full w-full flex-col overflow-hidden bg-[var(--sm-bg-shell)]">
      <header
        data-desktop-topbar="true"
        className="sm-desktop-drag flex h-[44px] shrink-0 items-center border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-rail)]"
      >
        {!sidebarCollapsed ? (
          <div className="hidden h-full w-[268px] shrink-0 items-center justify-between gap-2 border-r border-[var(--sm-hairline)] px-3 lg:flex">
            <div className="flex min-w-0 items-center gap-2">
              <div aria-hidden="true" data-macos-traffic-spacer="true" className="shrink-0" />
              <span className="truncate text-[13px] font-semibold text-[var(--sm-text)]">
                {currentDomainTitle}
              </span>
            </div>
            <IconButton label="收起侧边栏" size="sm" onClick={() => onSetSidebarCollapsed(true)}>
              <ChevronIcon direction="left" size={14} />
            </IconButton>
          </div>
        ) : null}

        <div
          data-desktop-title-row="true"
          data-sidebar-collapsed={sidebarCollapsed ? 'true' : 'false'}
          className="flex h-full min-w-0 flex-1 items-center justify-between gap-2 bg-[var(--sm-bg-stage)] px-3 sm:px-4"
        >
          <div className="flex min-w-0 items-center gap-2">
            {/* Explicit spacer prevents responsive px-* classes from ever letting content overlap macOS traffic lights. */}
            <div
              aria-hidden="true"
              data-macos-traffic-spacer="true"
              className={cn('shrink-0', sidebarCollapsed ? 'block' : 'block lg:hidden')}
            />
            <IconButton
              label="打开当前域导航"
              size="sm"
              className="lg:hidden"
              onClick={() => onSetMobileNavOpen(true)}
            >
              <MenuIcon size={16} />
            </IconButton>
            {sidebarCollapsed ? (
              <IconButton
                label="展开侧边栏"
                size="sm"
                className="hidden lg:inline-flex"
                onClick={() => onSetSidebarCollapsed(false)}
              >
                <ChevronIcon direction="right" size={14} />
              </IconButton>
            ) : null}
            <div className="flex min-w-0 items-center gap-2">
              <span className="truncate text-[13px] font-semibold text-[var(--sm-text)]">
                {topbarTitle}
              </span>
              {topbarSubtitle ? (
                <span className="hidden truncate text-[11.5px] text-[var(--sm-text-muted)] sm:inline">
                  / {topbarSubtitle}
                </span>
              ) : null}
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-1.5 sm:gap-2">
            <button
              type="button"
              onClick={() => onSetPaletteOpen(true)}
              aria-label="打开全局命令面板"
              className="sm-pressable inline-flex min-h-[28px] cursor-pointer items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 text-[12px] text-[var(--sm-text-muted)] hover:border-[var(--sm-border-hover)] hover:text-[var(--sm-text)]"
            >
              <SearchIcon size={13} />
              <span className="hidden sm:inline">跳转或操作…</span>
              <KbdKey className="hidden sm:inline-flex">⌘K</KbdKey>
            </button>

            {topbarExtra}

            <PopoverSelect
              ariaLabel="切换本设备实时刷新策略"
              prefixLabel="刷新"
              compact
              align="right"
              value={mode}
              options={REFRESH_MODE_OPTIONS}
              onChange={onSetMode}
              className="hidden sm:inline-block"
            />
          </div>
        </div>
      </header>

      <div
        className={cn(
          'grid min-h-0 flex-1 w-full grid-cols-1 grid-rows-[minmax(0,1fr)] overflow-hidden md:grid-cols-[52px_minmax(0,1fr)]',
          sidebarCollapsed
            ? 'lg:grid-cols-[52px_minmax(0,1fr)]'
            : 'lg:grid-cols-[52px_216px_minmax(0,1fr)]',
        )}
      >
        <ActivityRail
          activeDomain={activeDomain}
          alertTotal={alertTotal}
          theme={theme}
          onSelectDomain={onSelectDomain}
          onToggleTheme={onToggleTheme}
          onOpenSecurityLogin={onOpenSecurityLogin}
        />

        {!sidebarCollapsed ? (
          <aside className="hidden min-h-0 overflow-hidden border-r border-[var(--sm-hairline)] lg:block">
            <SidebarPanel
              workspaceName={workspaceName}
              workspaces={workspaces}
              activeWorkspaceId={activeWorkspaceId}
              onSwitchWorkspace={onSwitchWorkspace}
              activeDomain={activeDomain}
              activeKey={activeKey}
              activeRepoId={activeRepoId}
              activeRepoTab={activeRepoTab}
              repos={repos}
              gitHost={gitHost}
              activeProjectId={activeProjectId}
              activeProjectTab={activeProjectTab}
              pausedTaskCount={pausedTaskCount}
              projects={projects}
              devices={devices}
              onSelectDomain={onSelectDomain}
              onNavigate={onNavigate}
              hideDomainHeader
            />
          </aside>
        ) : null}

        <div className="relative flex min-h-0 flex-1 flex-col overflow-hidden bg-[var(--sm-bg-stage)]">
          <TopProgressBar active={fetchingCount > 0} />
          <main className="sm-content-enter min-h-0 flex-1 overflow-y-auto">{children}</main>
        </div>
      </div>

      <Drawer
        open={mobileNavOpen}
        onClose={() => onSetMobileNavOpen(false)}
        side="left"
        title={workspaceName}
        subtitle={`SoloMast ${workspaceVersion}`}
      >
        <div className="-mx-4 -my-4 flex-1">
          <SidebarPanel
            workspaceName={workspaceName}
            workspaces={workspaces}
            activeWorkspaceId={activeWorkspaceId}
            onSwitchWorkspace={onSwitchWorkspace}
            activeDomain={activeDomain}
            activeKey={activeKey}
            activeRepoId={activeRepoId}
            activeRepoTab={activeRepoTab}
            repos={repos}
            gitHost={gitHost}
            activeProjectId={activeProjectId}
            activeProjectTab={activeProjectTab}
            pausedTaskCount={pausedTaskCount}
            projects={projects}
            devices={devices}
            showDomainSwitcher
            onSelectDomain={onSelectDomain}
            onNavigate={onNavigate}
          />
        </div>
      </Drawer>

      <CommandPalette
        open={paletteOpen}
        onClose={() => onSetPaletteOpen(false)}
        items={commandItems}
      />
      <ToastViewport />
    </div>
  );
}
