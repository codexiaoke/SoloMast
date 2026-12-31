// @vitest-environment jsdom
import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createMemoryHistory, createRouter, Outlet, RouterProvider } from '@tanstack/react-router';
import { createRoot } from 'react-dom/client';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiClientProvider } from '../../core/api-context';
import { rootRoute } from '../../routes/__root';
import { feedbackRoute } from '../../routes/feedback';
import { publicFeedbackRoute } from '../../routes/public-feedback';

vi.mock('../../core/workspace-context', () => ({
  WorkspaceProvider: ({ children }: { children: React.ReactNode }) => children,
  useWorkspace: () => ({
    workspace: { id: 'wks_test', name: 'Personal' },
    user: { id: 'usr_test', role: 'super_admin' },
  }),
}));

const cleanups: Array<() => void> = [];
afterEach(() => {
  for (const fn of cleanups.splice(0)) fn();
});

async function mountFeedback(url: string, handler: (req: Request) => Response | Promise<Response>) {
  const client = createApiClient('https://panel.example');
  client.setConfig({ fetch: (input, init) => Promise.resolve(handler(new Request(input, init))) });
  const cache = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const router = createRouter({
    routeTree: rootRoute.addChildren([feedbackRoute, publicFeedbackRoute]),
    history: createMemoryHistory({ initialEntries: [url] }),
    context: { ConsoleLayout: Outlet, registerUnauthorizedHandler: vi.fn() },
  });
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  await router.load();
  const container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  cleanups.push(() => {
    root.unmount();
    cache.clear();
    container.remove();
  });
  root.render(
    <ApiClientProvider baseUrl="https://panel.example" client={client}>
      <QueryClientProvider client={cache}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </ApiClientProvider>,
  );
  return container;
}

describe('Feedback feature', () => {
  it('renders public feedback board and tracks a token without calling workspace APIs', async () => {
    const calls: string[] = [];
    await mountFeedback('/public/feedback/solomast-web?token=abcdefghijklmnop123456', (req) => {
      const path = new URL(req.url).pathname;
      calls.push(path);
      if (path === '/api/v1/public/feedback/solomast-web') {
        return Response.json({
          slug: 'solomast-web',
          displayName: 'SoloMast 反馈中心',
          welcomeMessage: '欢迎反馈问题',
          accentColor: '#4f46e5',
          allowPublicBoard: true,
          items: [
            {
              id: 'fbk_01',
              trackingCode: 'FBK-2026-AA11BB',
              category: 'feature',
              status: 'planned',
              title: '支持导出 Markdown 报告',
              detail: '希望一键导出',
              appVersion: 'v1.0.0',
              publicReply: '已纳入下一版计划',
              shippedVersion: '',
              upvoteCount: 5,
              createdAt: '2026-12-31T00:00:00Z',
              updatedAt: '2026-12-31T00:00:00Z',
            },
          ],
        });
      }
      if (path === '/api/v1/public/feedback/solomast-web/track') {
        return Response.json({
          trackingCode: 'FBK-2026-CC22DD',
          category: 'bug',
          status: 'shipped',
          title: '导出乱码修复',
          detail: 'Safari 中文异常',
          appVersion: 'v1.0.0',
          publicReply: '已随 v1.0.1 上线',
          shippedVersion: 'v1.0.1',
          merged: true,
          createdAt: '2026-12-31T00:00:00Z',
          updatedAt: '2026-12-31T00:00:00Z',
        });
      }
      return Response.json({}, { status: 404 });
    });

    await vi.waitFor(() => {
      expect(document.body.textContent).toContain('SoloMast 反馈中心');
      expect(document.body.textContent).toContain('FBK-2026-CC22DD');
      expect(document.body.textContent).toContain('已随 v1.0.1 上线');
      expect(document.body.textContent).toContain('已归并至同类主反馈跟踪');
    });
    expect(calls.some((c) => c.includes('/workspaces/'))).toBe(false);
  });

  it('loads workspace feedback inbox and converts an item to a linked task', async () => {
    let converted = false;
    await mountFeedback('/feedback', (req) => {
      const path = new URL(req.url).pathname;
      if (path.endsWith('/projects')) {
        return Response.json({
          items: [{ id: 'prj_1', workspaceId: 'wks_test', name: 'SoloMast', slug: 'solomast' }],
          total: 1,
          limit: 100,
          offset: 0,
        });
      }
      if (path.endsWith('/feedback/portals')) {
        return Response.json({ items: [] });
      }
      if (path.endsWith('/feedback/fbk_1/convert-task') && req.method === 'POST') {
        converted = true;
        return Response.json({
          id: 'fbk_1',
          workspaceId: 'wks_test',
          projectId: 'prj_1',
          projectName: 'SoloMast',
          projectSlug: 'solomast',
          trackingCode: 'FBK-2026-112233',
          category: 'bug',
          source: 'public_portal',
          status: 'in_progress',
          isPublic: false,
          title: '移动端菜单遮挡按钮',
          detail: '小屏下底部按钮被遮挡',
          reporterName: '访客',
          reporterContact: 'user@example.com',
          appVersion: 'v1.0.0',
          publicReply: '已转入开发',
          internalNotes: '',
          linkedWorkItemId: 'wrk_1',
          shippedVersion: '',
          upvoteCount: 0,
          createdAt: '2026-12-31T00:00:00Z',
          updatedAt: '2026-12-31T00:00:00Z',
        });
      }
      if (path.endsWith('/feedback')) {
        return Response.json({
          items: [
            {
              id: 'fbk_1',
              workspaceId: 'wks_test',
              projectId: 'prj_1',
              projectName: 'SoloMast',
              projectSlug: 'solomast',
              trackingCode: 'FBK-2026-112233',
              category: 'bug',
              source: 'public_portal',
              status: converted ? 'in_progress' : 'triage',
              isPublic: false,
              title: '移动端菜单遮挡按钮',
              detail: '小屏下底部按钮被遮挡',
              reporterName: '访客',
              reporterContact: 'user@example.com',
              appVersion: 'v1.0.0',
              publicReply: converted ? '已转入开发' : '',
              internalNotes: '',
              linkedWorkItemId: converted ? 'wrk_1' : undefined,
              shippedVersion: '',
              upvoteCount: 0,
              createdAt: '2026-12-31T00:00:00Z',
              updatedAt: '2026-12-31T00:00:00Z',
            },
          ],
          total: 1,
          limit: 50,
          offset: 0,
        });
      }
      return Response.json({}, { status: 404 });
    });

    await vi.waitFor(() => {
      expect(document.body.textContent).toContain('移动端菜单遮挡按钮');
      expect(document.body.textContent).toContain('user@example.com');
    });

    const btn = Array.from(document.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('一键转为项目任务'),
    );
    expect(btn).toBeTruthy();
    btn?.click();

    await vi.waitFor(() => {
      expect(converted).toBe(true);
      expect(document.body.textContent).toContain('已关联工作项');
    });
  });
});
