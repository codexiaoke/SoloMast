import { Outlet, useLocation, useNavigate } from '@tanstack/react-router';
import { useCallback, useEffect, useMemo, useRef } from 'react';

import { useWorkspaceEvents } from '../core/use-workspace-events';
import { useWorkspaceSummary } from '../core/use-workspace-summary';
import { useWorkspace } from '../core/workspace-context';
import { BrandMarkIcon } from '../shared/components/icons/glyphs';
import { AppShell } from '../shared/components/layout/app-shell';
import {
  buildPrimaryPillars,
  type PrimaryDomainId,
} from '../shared/components/layout/navigation-rails';
import { useThemeModeStore } from '../shared/hooks/use-theme-mode';
import { buildCommandItems, resolveRouteContext } from './console-navigation';

/** Root layout synchronizing real auth gating, SSE updates, L1 pillars, and L2 sidebar. */
export function ConsoleLayout() {
  const { authStatus, workspace, signOut } = useWorkspace();
  const location = useLocation();
  const navigate = useNavigate();
  const toggleTheme = useThemeModeStore((s) => s.toggleTheme);

  const isAuthPage = location.pathname === '/login';
  const isPublicPage = location.pathname.startsWith('/public/');
  const isProtected = !isAuthPage && !isPublicPage;
  const isReadyAuthed = authStatus === 'authenticated' && Boolean(workspace.id);

  // Maintain one real-time SSE connection for the authenticated workspace.
  useWorkspaceEvents(workspace.id, isReadyAuthed);

  const summary = useWorkspaceSummary(isReadyAuthed ? workspace.id : '');

  const projects = summary.data?.projects ?? [];
  const devices = summary.data?.devices ?? [];
  const approvals = summary.data?.approvals ?? [];
  const tasks = summary.data?.tasks ?? [];

  const ctx = resolveRouteContext(location.pathname, location.searchStr, projects);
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

      if (pathPart === '/operations') {
        void navigate({
          to: '/operations',
          search: { tab: tab === 'tasks' ? 'tasks' : 'approvals', selectedId },
        });
        return;
      }
      if (pathPart === '/agents') {
        const validTab = tab === 'sessions' || tab === 'models' || tab === 'mcp' ? tab : 'agents';
        void navigate({ to: '/agents', search: { tab: validTab } });
        return;
      }
      if (pathPart === '/infrastructure') {
        const validTab =
          tab === 'frp' || tab === 'domains' || tab === 'topology' || tab === 'drift'
            ? tab
            : 'apps';
        void navigate({ to: '/infrastructure', search: { tab: validTab } });
        return;
      }
      if (pathPart === '/repos') {
        void navigate({ to: '/repos' });
        return;
      }
      if (pathPart === '/observability') {
        const validTab = tab === 'logs' || tab === 'backups' ? tab : 'metrics';
        void navigate({ to: '/observability', search: { tab: validTab } });
        return;
      }
      if (pathPart === '/settings') {
        const validTab = tab === 'secrets' || tab === 'configs' ? tab : 'connections';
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
      if (pathPart?.startsWith('/projects/')) {
        const projectId = pathPart.replace('/projects/', '');
        void navigate({
          to: '/projects/$projectId',
          params: { projectId },
          search: { tab: 'handover' },
        });
        return;
      }
      void navigate({ to: '/' });
    },
    [navigate, signOut],
  );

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
        approvals,
        tasks,
        onNavigateTarget: navigateTarget,
        onToggleTheme: toggleTheme,
      }),
    [approvals, navigateTarget, projects, tasks, toggleTheme],
  );

  if (isAuthPage || isPublicPage) {
    return <Outlet />;
  }

  if (authStatus === 'loading' || !isReadyAuthed) {
    return (
      <div className="sm-auth-backdrop flex min-h-dvh flex-col items-center justify-center gap-3 px-4">
        <span className="inline-flex h-10 w-10 items-center justify-center rounded-[10px] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] text-[var(--sm-text)]">
          <BrandMarkIcon size={18} />
        </span>
        <p className="text-[12.5px] text-[var(--sm-text-muted)]">正在校验 SoloMast 面板会话…</p>
      </div>
    );
  }

  return (
    <AppShell
      workspaceName={workspace.name}
      workspaceVersion={workspace.version}
      activeDomain={ctx.domain}
      activeKey={ctx.activeKey}
      topbarTitle={ctx.title}
      topbarSubtitle={ctx.subtitle}
      pendingApprovalCount={summary.data?.pendingApprovalCount ?? 0}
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
