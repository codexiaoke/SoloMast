// @vitest-environment jsdom
import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createMemoryHistory, createRouter, Outlet, RouterProvider } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, expect, it, vi } from 'vitest';

import { ApiClientProvider } from '../core/api-context';
import { rootRoute } from '../routes/__root';
import { devicesRoute } from '../routes/devices';
import { infrastructureRoute } from '../routes/infrastructure';
import { projectDetailRoute } from '../routes/project-detail';

vi.mock('../core/workspace-context', () => ({
  WorkspaceProvider: ({ children }: { children: ReactNode }) => children,
  useWorkspace: () => ({
    workspace: { id: 'wks' },
    workspaces: [{ id: 'wks', role: 'owner' }],
    user: { id: 'user', role: 'super_admin' },
  }),
}));

const host = {
  id: 'edge',
  host: 'edge',
  online: false,
  samples: [],
  addresses: [],
  system: 'Linux',
  arch: 'x86_64',
  memory: 1,
  disk: 1,
  uptime: 1,
  cpu: 1,
};
const site = {
  id: 'web',
  spec: { name: 'Homepage', kind: 'site', type: 'static', hosts: ['example.org'] },
  revision: 1,
  applied: 1,
  state: 'running',
};
const app = {
  id: 'db',
  name: 'DB',
  deviceId: 'edge',
  state: 'stopped',
  current: {
    release: { app: 'postgresql', name: 'PostgreSQL', version: '17', parameters: [] },
    params: {},
    compose: '',
  },
};

function serve(url: URL) {
  const path = url.pathname;
  if (path.endsWith('/devices')) return Response.json({ items: [host], secure: true });
  if (path.endsWith('/hosting')) return Response.json({ records: [site] });
  if (path.endsWith('/app-store'))
    return Response.json({ devices: [], sources: [], instances: [app] });
  if (path.endsWith('/projects/blog'))
    return Response.json({
      id: 'blog',
      name: 'Blog',
      slug: 'blog',
      stage: 'building',
      workspaceId: 'wks',
      updatedAt: '2026-01-01T00:00:00Z',
    });
  if (path.endsWith('/topology')) {
    const nodes = ['edge', 'blog', 'db', 'web'].map((id, index) => ({
      id,
      kind: ['device', 'project', 'app', 'site'][index],
      label: id,
      state: 'unknown',
      environment: '',
      updatedAt: '',
      pending: false,
      manual: false,
    }));
    return Response.json({ nodes, edges: [], dependencies: [], dependents: [], incomplete: false });
  }
  return Response.json({ code: 'UNAVAILABLE', message: 'Not configured' }, { status: 404 });
}

afterEach(() => vi.unstubAllGlobals());

it.each([
  ['/devices?host=edge', 'edge'],
  ['/infrastructure?tab=sites&resource=web', 'web'],
  ['/infrastructure?tab=apps', 'db'],
  ['/projects/blog', 'blog'],
])('opens the focused topology from %s', async (path, id) => {
  vi.stubGlobal('scrollTo', vi.fn());
  const client = createApiClient('https://panel.example');
  const requests: URL[] = [];
  client.setConfig({
    fetch: async (input, init) => {
      const url = new URL(new Request(input, init).url);
      requests.push(url);
      return serve(url);
    },
  });
  const cache = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const router = createRouter({
    routeTree: rootRoute.addChildren([devicesRoute, infrastructureRoute, projectDetailRoute]),
    history: createMemoryHistory({ initialEntries: [path] }),
    context: { ConsoleLayout: Outlet, registerUnauthorizedHandler: vi.fn() },
  });
  await router.load();
  const container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  const click = async (label: string) => {
    const el = await vi.waitFor(() => {
      const match = Array.from(container.querySelectorAll<HTMLElement>('button,a')).find(
        (n) => n.textContent === label,
      );
      if (!match) throw Error(`Missing ${label}: ${container.textContent?.slice(0, 120)}`);
      return match;
    });
    el.click();
  };
  try {
    root.render(
      <ApiClientProvider client={client} baseUrl="https://panel.example">
        <QueryClientProvider client={cache}>
          <RouterProvider router={router} />
        </QueryClientProvider>
      </ApiClientProvider>,
    );
    if (id === 'db') {
      await click('已安装');
      await click('管理');
    }
    await click('资源拓扑');
    await vi.waitFor(() =>
      expect(container.querySelector('button[aria-pressed="true"]')?.textContent).toContain(id),
    );
    expect(router.state.location.search).toMatchObject({ tab: 'topology', resource: id });
    expect(
      requests.some(
        (r) =>
          r.pathname === '/api/v1/workspaces/wks/topology' && r.searchParams.get('focus') === id,
      ),
    ).toBe(true);
    await click('← 全部资源');
    await vi.waitFor(() => expect(router.state.location.search).toEqual({ tab: 'topology' }));
  } finally {
    root.unmount();
    cache.clear();
    container.remove();
  }
});
