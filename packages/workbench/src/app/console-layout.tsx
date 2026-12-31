import { Outlet, useLocation, useNavigate } from '@tanstack/react-router';
import { useCallback, useEffect, useMemo, useRef } from 'react';

import { useDesktopBridge } from '../core/desktop-context';
import { buildProjectModulePath, normalizeProjectTab } from '../core/project-space-types';
import { useWorkspaceEvents } from '../core/use-workspace-events';
import { useWorkspaceSummary } from '../core/use-workspace-summary';
import type { DeviceNode } from '../core/workbench-store';
import { useWorkspace } from '../core/workspace-context';
import { useDeviceInventory } from '../features/devices';
import { NotificationBell } from '../features/notifications';
import { useReposSidebarSummary } from '../features/repos';
import { AppShell } from '../shared/components/layout/app-shell';
import {
  buildPrimaryPillars,
  type PrimaryDomainId,
} from '../shared/components/layout/navigation-rails';
import { ConsoleShellSkeleton } from '../shared/components/ui/skeleton';
import { useThemeModeStore } from '../shared/hooks/use-theme-mode';
import { buildCommandItems, resolveRouteContext } from './console-navigation';

/** Root layout synchronizing real auth gating, SSE updates, L1 pillars, and L2 sidebar. */
export function ConsoleLayout() {
  const desktop = useDesktopBridge();
  const { authStatus, workspace, workspaces, user, signOut, switchWorkspace } = useWorkspace();
  const location = useLocation();
  const navigate = useNavigate();
  const toggleTheme = useThemeModeStore((s) => s.toggleTheme);

  const isAuthPage = location.pathname === '/login';
  const isPublicPage =
    location.pathname.startsWith('/public/') || location.pathname.startsWith('/invite/');
  const isProtected = !isAuthPage && !isPublicPage;
  const isReadyAuthed = authStatus === 'authenticated' && Boolean(workspace.id);

  // Maintain one real-time SSE connection for the authenticated workspace.
  useWorkspaceEvents(workspace.id, isReadyAuthed);

  const summary = useWorkspaceSummary(isReadyAuthed ? workspace.id : '');

  const projects = summary.data?.projects ?? [];
  const inventory = useDeviceInventory(
    isReadyAuthed &&
      user?.role === 'super_admin' &&
      workspaces.some((w) => w.id === workspace.id && w.role === 'owner')
      ? workspace.id
      : '',
  );
  const devices: DeviceNode[] = (inventory.data?.items ?? []).map((d) => ({
    id: d.id,
    name: d.host || d.id,
    status: !d.online ? 'offline' : d.paused ? 'warn' : 'online',
    role: d.system,
    note: d.arch,
    cpuLabel: !d.online
      ? '离线'
      : d.paused
        ? '已暂停'
        : d.cpu < 0
          ? '采集中'
          : `CPU ${d.cpu.toFixed(0)}%`,
  }));
  const tasks = summary.data?.tasks ?? [];

  const ctx = resolveRouteContext(location.pathname, location.searchStr, projects);
  const { repos, gitHost } = useReposSidebarSummary(
    isReadyAuthed && isProtected ? workspace.id : '',
    ctx.activeRepoId,
  );
  const currentRepo = repos.find((repo) => repo.id === ctx.activeRepoId);
  const lastPathByDomain = useRef<Partial<Record<PrimaryDomainId, string>>>({});

  // Redirect unauthenticated or unbootstrapped operators to /login on protected routes.
  useEffect(() => {
    if (isProtected && (authStatus === 'unauthenticated' || authStatus === 'needs_bootstrap')) {
      void navigate({ to: '/login', replace: true });
    }
  }, [authStatus, isProtected, navigate]);

  // Remember the last visited sub-route inside each L1 pillar so switching pillars feels seamless.
  useEffect(() => {
    if (isAuthPage || isPublicPage) return;
    lastPathByDomain.current[ctx.domain] = `${location.pathname}${location.searchStr}`;
  }, [ctx.domain, isAuthPage, isPublicPage, location.pathname, location.searchStr]);

  const navigateTarget = useCallback(
    (rawTo: string) => {
      if (rawTo === '/login') {
        void signOut().then(() => {
          void navigate({ to: '/login' });
        });
        return;
      }
      const [pathPart, queryPart] = rawTo.split('?');
      const searchParams = new URLSearchParams(queryPart ?? '');
      const tab = searchParams.get('tab') ?? undefined;
      const selectedId = searchParams.get('selectedId') ?? undefined;

      if (pathPart === '/devices') {
        void navigate({
          to: '/devices',
          search: {
            host: searchParams.get('host') ?? undefined,
            tab:
              tab === 'services' ||
              tab === 'processes' ||
              tab === 'ports' ||
              tab === 'terminal' ||
              tab === 'settings' ||
              tab === 'files'
                ? tab
                : undefined,
          },
        });
        return;
      }
      if (pathPart === '/operations') {
        void navigate({
          to: '/operations',
          search: { selectedId },
        });
        return;
      }
      if (pathPart === '/agents') {
        const validTab = tab === 'sessions' ? tab : 'models';
        void navigate({ to: '/agents', search: { tab: validTab } });
        return;
      }
      if (pathPart === '/infrastructure') {
        const validTab =
          tab === 'runtimes' ||
          tab === 'frp' ||
          tab === 'sites' ||
          tab === 'certificates' ||
          tab === 'templates' ||
          tab === 'gateways' ||
          tab === 'domains' ||
          tab === 'topology' ||
          tab === 'drift'
            ? tab
            : 'apps';
        void navigate({ to: '/infrastructure', search: { tab: validTab } });
        return;
      }
      if (pathPart === '/repos' || pathPart?.startsWith('/repos/')) {
        void navigate({ to: pathPart, search: Object.fromEntries(searchParams) });
        return;
      }
      if (pathPart === '/observability') {
        const validTab = tab === 'logs' || tab === 'backups' ? tab : 'metrics';
        void navigate({ to: '/observability', search: { tab: validTab } });
        return;
      }
      if (pathPart === '/settings') {
        const validTab =
          tab === 'connections' ||
          tab === 'configs' ||
          tab === 'agent-credentials' ||
          tab === 'notifications' ||
          tab === 'desktop' ||
          tab === 'team' ||
          tab === 'security'
            ? tab
            : 'secrets';
        void navigate({ to: '/settings', search: { tab: validTab } });
        return;
      }
      if (pathPart === '/ideas') {
        void navigate({ to: '/ideas', search: {} });
        return;
      }
      if (pathPart === '/timeline') {
        void navigate({ to: '/timeline', search: {} });
        return;
      }
      if (pathPart === '/my-work') {
        void navigate({ to: '/my-work' });
        return;
      }
      if (pathPart === '/projects') {
        void navigate({ to: '/projects' });
        return;
      }
      if (pathPart === '/projects/import') {
        void navigate({ to: '/projects/import' });
        return;
      }
      if (pathPart === '/feedback') {
        void navigate({ to: '/feedback' });
        return;
      }
      if (pathPart === '/releases') {
        void navigate({ to: '/releases' });
        return;
      }
      if (pathPart === '/errors') {
        const issueId = searchParams.get('issueId') ?? undefined;
        void navigate({ to: '/errors', search: { issueId } });
        return;
      }
      if (pathPart?.startsWith('/projects/')) {
        const parts = pathPart.split('/').filter(Boolean);
        const projectId = parts[1] ?? '';
        const subSegment = parts[2];
        const targetPath = subSegment
          ? `/projects/${projectId}/${subSegment}`
          : tab
            ? buildProjectModulePath(projectId, normalizeProjectTab(tab))
            : `/projects/${projectId}`;
        void navigate({ to: targetPath });
        return;
      }
      void navigate({ to: '/' });
    },
    [navigate, signOut],
  );

  // Follow deep links and native OS notification clicks emitted by Electron main.
  useEffect(() => {
    if (!desktop) return;
    return desktop.events.onNavigateRoute((route) => {
      navigateTarget(route);
    });
  }, [desktop, navigateTarget]);

  const selectDomain = (domain: PrimaryDomainId) => {
    const { top, settings } = buildPrimaryPillars(0);
    const pillar = [...top, settings].find((p) => p.id === domain);
    const defaultPath = pillar?.defaultPath ?? '/';
    const nextPath =
      domain === ctx.domain ? defaultPath : (lastPathByDomain.current[domain] ?? defaultPath);
    navigateTarget(nextPath);
  };

  const commandItems = useMemo(
    () =>
      buildCommandItems({
        projects,
        repos,
        gitHost,
        tasks,
        onNavigateTarget: navigateTarget,
        onToggleTheme: toggleTheme,
      }),
    [navigateTarget, projects, tasks, toggleTheme, repos, gitHost],
  );

  if (isAuthPage || isPublicPage) {
    return <Outlet />;
  }

  if (authStatus === 'loading' || !isReadyAuthed) {
    return <ConsoleShellSkeleton />;
  }

  return (
    <AppShell
      workspaceName={workspace.name}
      workspaceVersion={workspace.version}
      workspaces={workspaces}
      activeWorkspaceId={workspace.id}
      onSwitchWorkspace={switchWorkspace}
      activeDomain={ctx.domain}
      activeKey={ctx.activeKey}
      activeRepoId={ctx.activeRepoId}
      activeRepoTab={ctx.activeRepoTab}
      repos={repos}
      gitHost={gitHost}
      activeProjectId={ctx.activeProjectId}
      activeProjectTab={ctx.activeProjectTab}
      topbarTitle={currentRepo?.name ?? ctx.title}
      topbarSubtitle={ctx.subtitle}
      topbarExtra={<NotificationBell workspaceId={workspace.id} onNavigate={navigateTarget} />}
      pausedTaskCount={summary.data?.pausedTaskCount ?? 0}
      projects={projects}
      devices={devices}
      commandItems={commandItems}
      onSelectDomain={selectDomain}
      onNavigate={navigateTarget}
      onOpenSecurityLogin={() => {
        void signOut().then(() => {
          void navigate({ to: '/login' });
        });
      }}
    >
      <Outlet />
    </AppShell>
  );
}
