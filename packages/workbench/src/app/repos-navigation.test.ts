import { createMemoryHistory, createRouter } from '@tanstack/react-router';
import { describe, expect, it, vi } from 'vitest';
import { buildRepoModulePath, REPO_MODULES_META } from '../core/repo-space-types';
import { rootRoute } from '../routes/__root';
import { repoDetailRoute } from '../routes/repo-detail';
import { reposRoute } from '../routes/repos';
import { reposImportsRoute } from '../routes/repos-imports';
import { reposPullsRoute } from '../routes/repos-pulls';
import { buildPrimaryPillars } from '../shared/components/layout/navigation-rails';
import { getDomainSidebarItems } from '../shared/components/layout/sidebar-config';
import { buildCommandItems, resolveRouteContext } from './console-navigation';

describe('repository navigation', () => {
  it('has five primary domains and a distinct set of repository leaves', () => {
    const { top, settings } = buildPrimaryPillars(2);
    expect(top.map((p) => p.id)).toEqual(['workspace', 'projects', 'repos', 'ai', 'ops']);
    expect(settings.id).toBe('settings');
    expect(top[2]?.defaultPath).toBe('/repos');
    const items = getDomainSidebarItems('repos', 0, 0);
    expect(items.map((i) => i.to)).toEqual(['/repos', '/repos/pulls', '/repos/imports']);
    expect(getDomainSidebarItems('projects', 0, 0).some((i) => i.to.startsWith('/repos'))).toBe(
      false,
    );
    for (const item of items) {
      expect(item.unconnected).toBeFalsy();
      expect(resolveRouteContext(item.to, '', [])).toMatchObject({
        domain: 'repos',
        activeKey: item.key,
      });
    }
  });
  it('registers real child routes without shadowing static paths', async () => {
    const router = createRouter({
      routeTree: rootRoute.addChildren([
        reposRoute,
        repoDetailRoute,
        reposPullsRoute,
        reposImportsRoute,
      ]),
      history: createMemoryHistory({ initialEntries: ['/repos'] }),
      context: { registerUnauthorizedHandler: vi.fn(), ConsoleLayout: () => null },
    });
    await router.load();
    for (const { key, label } of REPO_MODULES_META) {
      const path = buildRepoModulePath('git_1', key);
      expect(resolveRouteContext(path, '', [])).toMatchObject({
        domain: 'repos',
        activeRepoId: 'git_1',
        activeRepoTab: key,
        subtitle: label,
      });
      const match = router.matchRoutes(path).at(-1);
      expect(match?.params).toMatchObject({ repositoryId: 'git_1' });
      expect(match?.routeId).toBe(`/repos/$repositoryId/${key === 'code' ? '' : key}`);
    }
    for (const path of ['/repos', '/repos/pulls', '/repos/imports'])
      expect(router.matchRoutes(path).at(-1)?.routeId).toBe(path);
    expect(resolveRouteContext('/public/repos/w/demo', '', [])).toMatchObject({
      domain: 'repos',
      activeKey: 'public-repo',
    });
  });
  it('opens repositories directly from the command palette', () => {
    const onNavigateTarget = vi.fn();
    const commands = buildCommandItems({
      projects: [],
      approvals: [],
      tasks: [],
      repos: [
        {
          id: 'git_1',
          name: 'demo',
          visibility: 'private',
          archived: false,
          deleted: false,
          defaultBranch: 'main',
        },
      ],
      onNavigateTarget,
      onToggleTheme: vi.fn(),
    });
    commands.find((c) => c.title === 'demo')?.onSelect();
    expect(onNavigateTarget).toHaveBeenCalledWith('/repos/git_1');
  });
});
