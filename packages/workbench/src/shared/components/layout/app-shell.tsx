import { useIsFetching } from '@tanstack/react-query';
import { type ReactNode, useEffect, useState } from 'react';
import { useDesktopBridge } from '../../../core/desktop-context';
import type { ProjectModuleKey } from '../../../core/project-space-types';
import type {
  GitHostSidebarStatus,
  RepoModuleKey,
  RepoSidebarItem,
} from '../../../core/repo-space-types';
import type { DeviceNode, ProjectRecord } from '../../../core/workbench-store';
import { REFRESH_MODE_OPTIONS, useRefreshModeStore } from '../../hooks/use-refresh-mode';
import { useThemeModeStore } from '../../hooks/use-theme-mode';
import { cn } from '../../lib/cn';
import { ChevronIcon, MenuIcon, SearchIcon, ThemeIcon } from '../icons/glyphs';
import { KbdKey } from '../ui/badge';
import { IconButton } from '../ui/button';
import { Drawer, ToastViewport } from '../ui/dialog-shells';
import { PopoverSelect } from '../ui/popover-select';
import { TopProgressBar } from '../ui/skeleton';
import { type CommandItem, CommandPalette } from './command-palette';
import { ActivityRail, MobileBottomDock, type PrimaryDomainId } from './navigation-rails';
import { SidebarPanel } from './sidebar-panel';

export interface AppShellProps {
  workspaceName: string;
  workspaceVersion: string;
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
  onSelectDomain: (domain: PrimaryDomainId) => void;
  onNavigate: (to: string) => void;
  onOpenSecurityLogin: () => void;
  children: ReactNode;
}

/** Compact Linear-proportioned contextual dual-rail console shell: 52px L1 rail + collapsible 216px L2 sidebar. */
export function AppShell({
  workspaceName,
  workspaceVersion,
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
  onSelectDomain,
  onNavigate,
  onOpenSecurityLogin,
  children,
}: AppShellProps) {
  const desktop = useDesktopBridge();
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const { mode, setMode } = useRefreshModeStore();
  const { theme, toggleTheme } = useThemeModeStore();
  const fetchingCount = useIsFetching();
  const alertTotal = pausedTaskCount;

  // Bind Cmd/Ctrl+K for global command palette and '[' for collapsing the L2 contextual sidebar.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        setPaletteOpen((prev) => !prev);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  const navigateAndClose = (to: string) => {
    setMobileNavOpen(false);
    onNavigate(to);
  };

  const handleDomainSelect = (domain: PrimaryDomainId) => {
    if (sidebarCollapsed) setSidebarCollapsed(false);
    onSelectDomain(domain);
  };

  return (
    <div className="flex h-full w-full flex-col overflow-hidden bg-[var(--sm-bg-shell)]">
      {desktop ? (
        <header
          data-desktop-titlebar="true"
          className="sm-desktop-drag flex h-[38px] shrink-0 items-center justify-between gap-3 border-b border-[var(--sm-hairline)] bg-[var(--sm-bg-shell)] px-3"
        >
          <div className="flex min-w-[78px] shrink-0 items-center gap-2" />

          <button
            type="button"
            onClick={() => setPaletteOpen(true)}
            aria-label="打开全局命令面板"
            className="sm-pressable inline-flex h-[26px] w-full max-w-[360px] cursor-pointer items-center justify-between gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-2.5 text-[12px] text-[var(--sm-text-muted)] hover:border-[var(--sm-border-hover)] hover:text-[var(--sm-text)]"
          >
            <span className="inline-flex items-center gap-1.5 truncate">
              <SearchIcon size={12.5} />
              <span className="truncate">跳转或操作…</span>
            </span>
            <KbdKey>⌘K</KbdKey>
          </button>

          <div className="flex shrink-0 items-center gap-1.5">
            {topbarExtra}
            <PopoverSelect
              ariaLabel="切换本设备实时刷新策略"
              prefixLabel="刷新"
              compact
              align="right"
              value={mode}
              options={REFRESH_MODE_OPTIONS}
              onChange={setMode}
            />
          </div>
        </header>
      ) : null}

      <div
        className={cn(
          'grid min-h-0 flex-1 w-full grid-cols-1 grid-rows-[minmax(0,1fr)] overflow-hidden bg-[var(--sm-bg-shell)] md:grid-cols-[52px_minmax(0,1fr)]',
          sidebarCollapsed
            ? 'lg:grid-cols-[52px_minmax(0,1fr)]'
            : 'lg:grid-cols-[52px_216px_minmax(0,1fr)]',
        )}
      >
        <ActivityRail
          activeDomain={activeDomain}
          alertTotal={alertTotal}
          theme={theme}
          onSelectDomain={handleDomainSelect}
          onToggleTheme={toggleTheme}
          onOpenSecurityLogin={onOpenSecurityLogin}
        />

        {!sidebarCollapsed ? (
          <aside
            data-desktop-sidebar="true"
            className="hidden min-h-0 overflow-hidden border-r border-[var(--sm-hairline)] lg:block"
          >
            <SidebarPanel
              workspaceName={workspaceName}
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
              onSelectDomain={handleDomainSelect}
              onNavigate={navigateAndClose}
              onCollapse={() => setSidebarCollapsed(true)}
            />
          </aside>
        ) : null}

        <div className="flex min-h-0 flex-col pb-[var(--sm-mobile-dock-h)] md:p-2 md:pb-2">
          <div className="sm-stage-surface relative flex min-h-0 flex-1 flex-col overflow-hidden border-[var(--sm-stage-rim)] md:rounded-[10px] md:border">
            <TopProgressBar active={fetchingCount > 0} />
            <header
              data-desktop-topbar="true"
              className="sm-desktop-drag flex h-[var(--sm-topbar-h)] shrink-0 items-center justify-between gap-2 border-b border-[var(--sm-hairline)] px-3 sm:px-4"
            >
              <div className="flex min-w-0 items-center gap-2">
                <IconButton
                  label="打开当前域导航"
                  size="sm"
                  className="lg:hidden"
                  onClick={() => setMobileNavOpen(true)}
                >
                  <MenuIcon size={16} />
                </IconButton>
                {sidebarCollapsed ? (
                  <IconButton
                    label="展开侧边栏"
                    size="sm"
                    className="hidden lg:inline-flex"
                    onClick={() => setSidebarCollapsed(false)}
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

              {!desktop ? (
                <div className="flex shrink-0 items-center gap-1.5 sm:gap-2">
                  <button
                    type="button"
                    onClick={() => setPaletteOpen(true)}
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
                    onChange={setMode}
                    className="hidden sm:inline-block"
                  />

                  <IconButton
                    label={theme === 'dark' ? '切换浅色外观' : '切换深色外观'}
                    size="sm"
                    onClick={toggleTheme}
                    className="md:hidden"
                  >
                    <ThemeIcon size={14} />
                  </IconButton>
                </div>
              ) : null}
            </header>

            <main className="sm-content-enter min-h-0 flex-1 overflow-y-auto">{children}</main>
          </div>
        </div>

        <MobileBottomDock
          activeDomain={activeDomain}
          alertTotal={alertTotal}
          onSelectDomain={(domain) => {
            onSelectDomain(domain);
          }}
        />

        <Drawer
          open={mobileNavOpen}
          onClose={() => setMobileNavOpen(false)}
          side="left"
          title={workspaceName}
          subtitle={`SoloMast ${workspaceVersion}`}
        >
          <div className="-mx-4 -my-4 flex-1">
            <SidebarPanel
              workspaceName={workspaceName}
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
              onSelectDomain={(domain) => {
                onSelectDomain(domain);
              }}
              onNavigate={navigateAndClose}
            />
          </div>
        </Drawer>

        <CommandPalette
          open={paletteOpen}
          onClose={() => setPaletteOpen(false)}
          items={commandItems}
        />
        <ToastViewport />
      </div>
    </div>
  );
}
