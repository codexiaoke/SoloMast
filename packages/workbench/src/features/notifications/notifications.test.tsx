// @vitest-environment jsdom
import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { ApiClientProvider } from '../../core/api-context';
import { NotificationBell } from './components/notification-bell';
import { NotificationSettingsPage } from './pages/notification-settings';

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

function mountNotify(ui: ReactNode, handler: (req: Request) => Response | Promise<Response>) {
  const client = createApiClient('https://panel.example');
  client.setConfig({
    fetch: (input, init) => Promise.resolve(handler(new Request(input, init))),
  });
  const cache = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  HTMLDialogElement.prototype.showModal = function () {
    this.setAttribute('open', '');
  };
  HTMLDialogElement.prototype.close = function () {
    this.removeAttribute('open');
  };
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
      <QueryClientProvider client={cache}>{ui}</QueryClientProvider>
    </ApiClientProvider>,
  );
  return container;
}

describe('Unified Message Center & Notification Channels', () => {
  it('renders unread badge on bell, opens drawer, acknowledges message, and jumps to link', async () => {
    let read = false;
    let acked = false;
    const onNavigate = vi.fn();

    const container = mountNotify(
      <NotificationBell workspaceId="wks_test" onNavigate={onNavigate} />,
      (req) => {
        const path = new URL(req.url).pathname;
        if (path === '/api/v1/notifications/ntf_01abc/acknowledge' && req.method === 'POST') {
          read = true;
          acked = true;
          return Response.json({
            id: 'ntf_01abc',
            workspaceId: 'wks_test',
            workspaceName: 'Personal',
            category: 'feedback',
            eventType: 'feedback.submitted',
            severity: 'info',
            title: '[ClipNote] 收到新用户反馈：导出 PDF 乱码',
            body: '中文字体在 Safari 下未正确嵌入。',
            linkPath: '/feedback',
            resourceType: 'feedback_item',
            resourceId: 'fbk_01abc',
            readAt: '2026-12-31T12:05:00Z',
            acknowledgedAt: '2026-12-31T12:05:00Z',
            createdAt: '2026-12-31T12:00:00Z',
          });
        }
        if (path === '/api/v1/notifications' && req.method === 'GET') {
          return Response.json({
            items: [
              {
                id: 'ntf_01abc',
                workspaceId: 'wks_test',
                workspaceName: 'Personal',
                category: 'feedback',
                eventType: 'feedback.submitted',
                severity: 'info',
                title: '[ClipNote] 收到新用户反馈：导出 PDF 乱码',
                body: '中文字体在 Safari 下未正确嵌入。',
                linkPath: '/feedback',
                resourceType: 'feedback_item',
                resourceId: 'fbk_01abc',
                readAt: read ? '2026-12-31T12:05:00Z' : null,
                acknowledgedAt: acked ? '2026-12-31T12:05:00Z' : null,
                createdAt: '2026-12-31T12:00:00Z',
              },
            ],
            total: 1,
            unreadCount: read ? 0 : 1,
            limit: 40,
            offset: 0,
          });
        }
        return Response.json({}, { status: 404 });
      },
    );

    await waitForCondition(() =>
      Boolean(container.querySelector('button[aria-label*="1 条未读"]')),
    );
    const bell = container.querySelector<HTMLButtonElement>('button[aria-label*="1 条未读"]');
    bell?.click();

    await waitForCondition(() =>
      (container.textContent ?? '').includes('[ClipNote] 收到新用户反馈：导出 PDF 乱码'),
    );

    const ackBtn = Array.from(container.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === '确认收到',
    );
    ackBtn?.click();
    await waitForCondition(() => (container.textContent ?? '').includes('已确认'));

    const openBtn = Array.from(container.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === '查看详情',
    );
    openBtn?.click();
    expect(onNavigate).toHaveBeenCalledWith('/feedback');
  });

  it('lists channels, triggers connectivity test, and retries a failed delivery', async () => {
    let deliveryStatus: 'failed' | 'queued' = 'failed';
    let tested = false;

    const container = mountNotify(<NotificationSettingsPage />, (req) => {
      const path = new URL(req.url).pathname;
      if (path.endsWith('/notification-channels/nch_01demo/test') && req.method === 'POST') {
        tested = true;
        return Response.json({
          id: 'ndl_01test',
          workspaceId: 'wks_test',
          channelId: 'nch_01demo',
          channelName: '飞书值班群',
          channelKind: 'feishu',
          messageId: '',
          eventType: 'notify.test',
          title: 'SoloMast 通知渠道连通性测试',
          status: 'succeeded',
          attemptCount: 1,
          httpStatus: 200,
          errorMessage: '',
          createdAt: '2026-12-31T12:10:00Z',
          deliveredAt: '2026-12-31T12:10:00Z',
        });
      }
      if (path.endsWith('/notification-channels') && req.method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'nch_01demo',
              workspaceId: 'wks_test',
              name: '飞书值班群',
              kind: 'feishu',
              enabled: true,
              events: ['feedback'],
              minSeverity: 'info',
              targetSummary: 'open.feishu.cn/open-apis/bot/…',
              lastStatus: tested ? 'succeeded' : '',
              lastError: '',
              lastTestedAt: tested ? '2026-12-31T12:10:00Z' : null,
              createdAt: '2026-12-31T11:00:00Z',
              updatedAt: '2026-12-31T11:00:00Z',
            },
          ],
        });
      }
      if (path.endsWith('/notification-deliveries/ndl_01fail/retry') && req.method === 'POST') {
        deliveryStatus = 'queued';
        return Response.json({
          id: 'ndl_01fail',
          workspaceId: 'wks_test',
          channelId: 'nch_01demo',
          channelName: '飞书值班群',
          channelKind: 'feishu',
          messageId: 'ntf_01abc',
          eventType: 'feedback.submitted',
          title: '新用户反馈',
          status: 'queued',
          attemptCount: 1,
          httpStatus: 500,
          errorMessage: '',
          createdAt: '2026-12-31T12:01:00Z',
          deliveredAt: null,
        });
      }
      if (path.endsWith('/notification-deliveries') && req.method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'ndl_01fail',
              workspaceId: 'wks_test',
              channelId: 'nch_01demo',
              channelName: '飞书值班群',
              channelKind: 'feishu',
              messageId: 'ntf_01abc',
              eventType: 'feedback.submitted',
              title: '新用户反馈',
              status: deliveryStatus,
              attemptCount: 1,
              httpStatus: 500,
              errorMessage: deliveryStatus === 'failed' ? 'Endpoint returned HTTP 500.' : '',
              createdAt: '2026-12-31T12:01:00Z',
              deliveredAt: null,
            },
          ],
          total: 1,
          limit: 40,
          offset: 0,
        });
      }
      return Response.json({}, { status: 404 });
    });

    await waitForCondition(() => (container.textContent ?? '').includes('飞书值班群'));
    const testBtn = Array.from(container.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === '发送测试',
    );
    testBtn?.click();
    await waitForCondition(() => (container.textContent ?? '').includes('最近投递正常'));

    const deliveriesTab = Array.from(container.querySelectorAll('button')).find((b) =>
      (b.textContent ?? '').includes('投递日志'),
    );
    deliveriesTab?.click();
    await waitForCondition(() =>
      (container.textContent ?? '').includes('Endpoint returned HTTP 500.'),
    );

    const retryBtn = Array.from(container.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === '重试投递',
    );
    retryBtn?.click();
    await waitForCondition(() => (container.textContent ?? '').includes('队列中'));
  });
});
