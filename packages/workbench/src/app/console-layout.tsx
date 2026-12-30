import { Outlet, useLocation, useNavigate } from '@tanstack/react-router';
import { useCallback, useEffect, useMemo, useRef } from 'react';

import { useWorkspaceSummary } from '../core/use-workspace-summary';
import { useWorkspace } from '../core/workspace-context';
import { AppShell } from '../shared/components/layout/app-shell';
import {
  buildPrimaryPillars,
  type PrimaryDomainId,
} from '../shared/components/layout/navigation-rails';
import { useThemeModeStore } from '../shared/hooks/use-theme-mode';
import { buildCommandItems, resolveRouteContext } from './console-navigation';

/** Root layout synchronizing L1 pillars, contextual L2 sidebar, and per-domain route memory. */
export function ConsoleLayout() {
  const { workspace, signOut } = useWorkspace();
  const location = useLocation();
  const navigate = useNavigate();
  const toggleTheme = useThemeModeStore((s) => s.toggleTheme);
  const summary = useWorkspaceSummary(workspace.id);

  const projects = summary.data?.projects ?? [];
  const devices = summary.data?.devices ?? [];
  const approvals = summary.data?.approvals ?? [];
  const tasks = summary.data?.tasks ?? [];

  const ctx = resolveRouteContext(location.pathname, location.searchStr, projects);
  const lastPathByDomain = useRef<Partial<Record<PrimaryDomainId, string>>>({});

  // Remember the last visited sub-route inside each L1 pillar so switching pillars feels seamless.
  useEffect(() => {
    if (location.pathname === '/login' || location.pathname.startsWith('/public/')) return;
    lastPathByDomain.current[ctx.domain] = `${location.pathname}${location.searchStr}`;
  }, [ctx.domain, location.pathname, location.searchStr]);

  const navigateTarget = useCallback(
    (rawTo: string) => {
      if (rawTo === '/login') {
        signOut();
        void navigate({ to: '/login' });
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
    // Clicking an inactive L1 pillar restores its last visited sub-page; clicking active resets to root.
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

  if (location.pathname === '/login' || location.pathname.startsWith('/public/')) {
    return <Outlet />;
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
        signOut();
        void navigate({ to: '/login' });
      }}
    >
      <Outlet />
    </AppShell>
  );
}
