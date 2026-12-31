// @vitest-environment jsdom
import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createMemoryHistory, createRouter, Outlet, RouterProvider } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { ApiClientProvider } from '../../core/api-context';
import { rootRoute } from '../../routes/__root';
import { errorsRoute } from '../../routes/errors';

vi.mock('../../core/workspace-context', () => ({
  WorkspaceProvider: ({ children }: { children: ReactNode }) => children,
  useWorkspace: () => ({
    workspace: { id: 'wks_test', name: 'Personal', version: '0.1.0-dev' },
    user: { id: 'usr_test', role: 'super_admin' },
  }),
}));

const cleanups: Array<() => void> = [];
afterEach(() => {
  for (const fn of cleanups.splice(0)) fn();
});

async function waitForCondition(check: () => boolean, timeoutMs = 2000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    if (check()) return;
    await new Promise((r) => setTimeout(r, 20));
  }
  throw new Error('Timed out waiting for DOM condition');
}

async function mountErrors(handler: (req: Request) => Response | Promise<Response>) {
  const client = createApiClient('https://panel.example');
  client.setConfig({
    fetch: (input, init) => Promise.resolve(handler(new Request(input, init))),
  });
  const cache = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([errorsRoute]),
    history: createMemoryHistory({ initialEntries: ['/errors'] }),
    context: { ConsoleLayout: Outlet, registerUnauthorizedHandler: vi.fn() },
  });
  HTMLDialogElement.prototype.showModal = function () {
    this.setAttribute('open', '');
  };
  HTMLDialogElement.prototype.close = function () {
    this.removeAttribute('open');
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

describe('Application Error Center feature', () => {
  it('renders aggregated issues, displays sanitized stack trace, and converts issue to project task', async () => {
    let linkedTaskId: string | null = null;
    let status: 'open' | 'in_progress' = 'open';

    const container = await mountErrors((req) => {
      const path = new URL(req.url).pathname;
      if (path.endsWith('/projects') && req.method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'prj_01demo',
              workspaceId: 'wks_test',
              name: 'ClipNote',
              slug: 'clipnote',
              summary: '',
              stage: 'active',
              repoUrl: '',
              createdAt: '2026-12-31T00:00:00Z',
              updatedAt: '2026-12-31T00:00:00Z',
            },
          ],
          total: 1,
          limit: 100,
          offset: 0,
        });
      }
      if (path.endsWith('/error-sources') && req.method === 'GET') {
        return Response.json({ items: [] });
      }
      if (path.endsWith('/errors/eiss_01demo/convert-task') && req.method === 'POST') {
        linkedTaskId = 'wit_01task';
        status = 'in_progress';
        return Response.json({
          id: 'eiss_01demo',
          workspaceId: 'wks_test',
          projectId: 'prj_01demo',
          projectName: 'ClipNote',
          projectSlug: 'clipnote',
          shortCode: 'ERR-2026-AA11BB',
          exceptionType: 'TypeError',
          title: 'TypeError: Cannot read properties of undefined',
          culprit: 'at exportPdf (src/editor/export.ts:142:9)',
          level: 'error',
          platform: 'web',
          environment: 'production',
          status,
          isTest: false,
          eventCount: 12,
          affectedUsersKnown: false,
          affectedUsersCount: 0,
          firstRelease: 'v1.4.0',
          lastRelease: 'v1.4.2',
          resolvedRelease: '',
          linkedWorkItemId: linkedTaskId,
          linkedCommit: '',
          notes: '',
          firstSeenAt: '2026-12-31T10:00:00Z',
          lastSeenAt: '2026-12-31T12:00:00Z',
          createdAt: '2026-12-31T10:00:00Z',
          updatedAt: '2026-12-31T12:00:00Z',
        });
      }
      if (path.endsWith('/errors/eiss_01demo') && req.method === 'GET') {
        return Response.json({
          issue: {
            id: 'eiss_01demo',
            workspaceId: 'wks_test',
            projectId: 'prj_01demo',
            projectName: 'ClipNote',
            projectSlug: 'clipnote',
            shortCode: 'ERR-2026-AA11BB',
            exceptionType: 'TypeError',
            title: 'TypeError: Cannot read properties of undefined',
            culprit: 'at exportPdf (src/editor/export.ts:142:9)',
            level: 'error',
            platform: 'web',
            environment: 'production',
            status,
            isTest: false,
            eventCount: 12,
            affectedUsersKnown: false,
            affectedUsersCount: 0,
            firstRelease: 'v1.4.0',
            lastRelease: 'v1.4.2',
            resolvedRelease: '',
            linkedWorkItemId: linkedTaskId,
            linkedCommit: '',
            notes: '',
            firstSeenAt: '2026-12-31T10:00:00Z',
            lastSeenAt: '2026-12-31T12:00:00Z',
            createdAt: '2026-12-31T10:00:00Z',
            updatedAt: '2026-12-31T12:00:00Z',
          },
          events: [
            {
              id: 'eevt_01demo',
              issueId: 'eiss_01demo',
              exceptionType: 'TypeError',
              message: 'Cannot read properties of undefined',
              stackTrace: 'TypeError: Cannot read\n    at exportPdf (src/editor/export.ts:142:9)',
              level: 'error',
              platform: 'web',
              environment: 'production',
              releaseVersion: 'v1.4.2',
              channel: 'stable',
              tags: { browser: 'Safari 18' },
              context: { requestUrl: 'https://clipnote.app/export?redacted=1' },
              isTest: false,
              occurredAt: '2026-12-31T12:00:00Z',
              receivedAt: '2026-12-31T12:00:01Z',
            },
          ],
        });
      }
      if (path.endsWith('/errors') && req.method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'eiss_01demo',
              workspaceId: 'wks_test',
              projectId: 'prj_01demo',
              projectName: 'ClipNote',
              projectSlug: 'clipnote',
              shortCode: 'ERR-2026-AA11BB',
              exceptionType: 'TypeError',
              title: 'TypeError: Cannot read properties of undefined',
              culprit: 'at exportPdf (src/editor/export.ts:142:9)',
              level: 'error',
              platform: 'web',
              environment: 'production',
              status,
              isTest: false,
              eventCount: 12,
              affectedUsersKnown: false,
              affectedUsersCount: 0,
              firstRelease: 'v1.4.0',
              lastRelease: 'v1.4.2',
              resolvedRelease: '',
              linkedWorkItemId: linkedTaskId,
              linkedCommit: '',
              notes: '',
              firstSeenAt: '2026-12-31T10:00:00Z',
              lastSeenAt: '2026-12-31T12:00:00Z',
              createdAt: '2026-12-31T10:00:00Z',
              updatedAt: '2026-12-31T12:00:00Z',
            },
          ],
          total: 1,
          limit: 50,
          offset: 0,
          stats: { openCount: 1, regressedCount: 0, events24h: 12, droppedToday: 0 },
        });
      }
      return Response.json({}, { status: 404 });
    });

    await waitForCondition(() => (container.textContent ?? '').includes('ERR-2026-AA11BB'));
    expect(container.textContent).toContain('影响 未知');
    await waitForCondition(() =>
      (container.textContent ?? '').includes('脱敏堆栈与发生现场'),
    );
    expect(container.textContent).toContain('Safari 18');

    const convBtn = Array.from(container.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === '一键转为项目任务',
    );
    expect(convBtn).toBeTruthy();
    convBtn?.click();
    await waitForCondition(() => (container.textContent ?? '').includes('查看关联任务'));
  });
});
