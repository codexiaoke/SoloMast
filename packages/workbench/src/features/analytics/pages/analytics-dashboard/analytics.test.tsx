// @vitest-environment jsdom

import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiClientProvider } from '../../../../core/api-context';
import { AnalyticsDashboardPage } from './index';

vi.mock('../../../../core/workspace-context', () => ({
  useWorkspace: () => ({
    workspace: { id: 'wks_ana_01', name: '数据空间', kind: 'personal' },
    workspaces: [],
    user: { id: 'usr_owner', username: 'xiaoke', role: 'super_admin' },
    refreshSession: vi.fn().mockResolvedValue(undefined),
    switchWorkspace: vi.fn(),
  }),
}));

async function waitForText(container: HTMLElement, text: string) {
  for (let i = 0; i < 40; i += 1) {
    if (container.textContent?.includes(text)) return;
    await new Promise((r) => setTimeout(r, 15));
  }
  throw new Error(`Timed out waiting for text: ${text}. Got: ${container.textContent ?? ''}`);
}

describe('AnalyticsDashboardPage', () => {
  let container: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    (globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT =
      true;
    container = document.createElement('div');
    document.body.appendChild(container);
    root = createRoot(container);
  });

  afterEach(() => {
    act(() => root.unmount());
    container.remove();
  });

  it('renders cross-project overview, unconnected tags, and per-version detail view', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
      const json = (body: unknown) =>
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      if (url.includes('/analytics/overview')) {
        return json({
          days: 14,
          totalProjects: 2,
          connectedProjects: 1,
          totalDau: 28,
          totalWau: 94,
          totalEvents: 1240,
          projects: [
            {
              projectId: 'prj_web',
              projectName: 'SoloMast Web',
              projectSlug: 'solomast-web',
              connected: true,
              enabled: true,
              dau: 28,
              wau: 94,
              eventsInPeriod: 1240,
              eventsToday: 112,
              droppedToday: 0,
              latestVersion: '1.2.0',
              openErrors: 2,
              openFeedback: 5,
            },
            {
              projectId: 'prj_lab',
              projectName: '未接入实验项目',
              projectSlug: 'lab-demo',
              connected: false,
              enabled: false,
              dau: 0,
              wau: 0,
              eventsInPeriod: 0,
              eventsToday: 0,
              droppedToday: 0,
              latestVersion: '',
              openErrors: 0,
              openFeedback: 1,
            },
          ],
        });
      }
      if (url.includes('/analytics/summary')) {
        return json({
          projectId: 'prj_web',
          projectName: 'SoloMast Web',
          connected: true,
          days: 14,
          dau: 28,
          wau: 94,
          totalEvents: 1240,
          openErrors: 2,
          openFeedback: 5,
          daily: [{ day: '2026-12-31', activeUsers: 28, events: 112 }],
          versions: [
            {
              version: '1.2.0',
              channel: 'stable',
              activeUsers: 24,
              events: 1000,
              sharePercent: 80.6,
              lastSeenAt: '2026-12-31T08:00:00Z',
            },
          ],
          platforms: [{ key: 'macos', events: 900, users: 20 }],
          topEvents: [{ key: 'app_open', events: 600, users: 28 }],
          topPaths: [{ key: '/dashboard', events: 420, users: 22 }],
        });
      }
      return json({});
    });

    const client = createApiClient('http://127.0.0.1:8080');
    client.setConfig({
      fetch: (input, init) => Promise.resolve(fetchMock(new Request(input, init))),
    });
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });

    await act(async () => {
      root.render(
        <ApiClientProvider client={client} baseUrl="http://127.0.0.1:8080">
          <QueryClientProvider client={qc}>
            <AnalyticsDashboardPage />
          </QueryClientProvider>
        </ApiClientProvider>,
      );
    });

    await waitForText(container, 'SoloMast Web');
    expect(container.textContent).toContain('未接入埋点');
    expect(container.textContent).toContain('2 异常');

    const detailBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('版本与趋势'),
    );
    await act(async () => {
      detailBtn?.click();
    });
    await waitForText(container, '版本分布与采用率');
    expect(container.textContent).toContain('80.6%');
  });
});
