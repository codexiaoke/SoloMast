// @vitest-environment jsdom
import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, describe, expect, it, vi } from 'vitest';

import { ApiClientProvider } from '../../../../core/api-context';
import { AccountSecurityPage } from './index';

vi.mock('../../../../core/workspace-context', () => ({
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

function mountSecurity(handler: (req: Request) => Response | Promise<Response>) {
  const client = createApiClient('https://panel.example');
  client.setConfig({
    fetch: (input, init) => Promise.resolve(handler(new Request(input, init))),
  });
  const cache = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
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
        <AccountSecurityPage />
      </QueryClientProvider>
    </ApiClientProvider>,
  );
  return container;
}

describe('Account Security & Audit Center', () => {
  it('enables TOTP with recovery codes, revokes another session, and lists audit logs', async () => {
    let totpEnabled = false;
    let sessions = [
      {
        id: 'ses_current',
        userAgent: 'Chrome macOS',
        ipAddr: '127.0.0.1',
        current: true,
        lastSeenAt: '2026-12-31T14:00:00Z',
        expiresAt: '2027-01-07T14:00:00Z',
        createdAt: '2026-12-31T10:00:00Z',
      },
      {
        id: 'ses_other',
        userAgent: 'Safari iPhone',
        ipAddr: '198.51.100.2',
        current: false,
        lastSeenAt: '2026-12-31T13:00:00Z',
        expiresAt: '2027-01-07T13:00:00Z',
        createdAt: '2026-12-31T09:00:00Z',
      },
    ];

    const container = mountSecurity((req) => {
      const path = new URL(req.url).pathname;
      if (path === '/api/v1/auth/me') {
        return Response.json({
          user: {
            id: 'usr_test',
            username: 'xiaoke',
            displayName: 'Xiaoke',
            role: 'super_admin',
            isActive: true,
            totpEnabled,
            createdAt: '2026-12-31T00:00:00Z',
            updatedAt: '2026-12-31T00:00:00Z',
          },
          totpEnabled,
          defaultWorkspace: {
            id: 'wks_test',
            slug: 'personal',
            name: 'Personal',
            kind: 'personal',
            role: 'owner',
            createdAt: '2026-12-31T00:00:00Z',
            updatedAt: '2026-12-31T00:00:00Z',
          },
          currentSessionId: 'ses_current',
        });
      }
      if (path === '/api/v1/auth/totp/setup' && req.method === 'POST') {
        return Response.json({
          secret: 'JBSWY3DPEHPK3PXP',
          otpauthUri: 'otpauth://totp/SoloMast:xiaoke?secret=JBSWY3DPEHPK3PXP',
          issuer: 'SoloMast',
          accountName: 'xiaoke',
        });
      }
      if (path === '/api/v1/auth/totp/confirm' && req.method === 'POST') {
        totpEnabled = true;
        return Response.json({
          enabled: true,
          confirmedAt: '2026-12-31T14:10:00Z',
          recoveryCodes: ['ABCD-1234', 'EFGH-5678'],
        });
      }
      if (path === '/api/v1/auth/sessions' && req.method === 'GET') {
        return Response.json({ items: sessions });
      }
      if (path === '/api/v1/auth/sessions/ses_other' && req.method === 'DELETE') {
        sessions = sessions.filter((s) => s.id !== 'ses_other');
        return new Response(null, { status: 204 });
      }
      if (path.endsWith('/audit-logs') && req.method === 'GET') {
        return Response.json({
          items: [
            {
              id: 'aud_01',
              action: 'auth.password.changed',
              targetType: 'user',
              targetId: 'usr_test',
              actorUsername: 'xiaoke',
              actorDisplayName: 'Xiaoke',
              result: 'success',
              ipAddr: '127.0.0.1',
              details: { revokedOtherSessions: 1 },
              createdAt: '2026-12-31T14:05:00Z',
            },
          ],
          total: 1,
          limit: 50,
          offset: 0,
        });
      }
      return Response.json({}, { status: 404 });
    });

    await waitForCondition(() => (container.textContent ?? '').includes('开启 TOTP 两步验证'));
    const startBtn = Array.from(container.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === '开启 TOTP 两步验证',
    );
    startBtn?.click();
    await waitForCondition(() => (container.textContent ?? '').includes('JBSWY3DPEHPK3PXP'));

    // Switch to Sessions tab and revoke Safari iPhone session.
    const sessionsTab = Array.from(container.querySelectorAll('button')).find((b) =>
      (b.textContent ?? '').includes('在线会话'),
    );
    sessionsTab?.click();
    await waitForCondition(() => (container.textContent ?? '').includes('Safari iPhone'));
    const kickBtn = Array.from(container.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === '强制下线',
    );
    kickBtn?.click();
    await waitForCondition(() => !(container.textContent ?? '').includes('Safari iPhone'));

    // Switch to Audit Logs tab and inspect redacted audit record.
    const auditTab = Array.from(container.querySelectorAll('button')).find((b) =>
      (b.textContent ?? '').includes('安全审计日志'),
    );
    auditTab?.click();
    await waitForCondition(() => (container.textContent ?? '').includes('auth.password.changed'));
    expect(container.textContent).toContain('revokedOtherSessions=1');
  });
});
