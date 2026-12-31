// @vitest-environment jsdom

import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiClientProvider } from '../../../../core/api-context';
import { LogCenterView } from './sections/log-center-view';

vi.mock('../../../../core/workspace-context', () => ({
  useWorkspace: () => ({
    workspace: { id: 'wks_log_01', name: '日志空间', kind: 'personal' },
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

describe('LogCenterView', () => {
  let container: HTMLDivElement;
  let root: Root;

  beforeEach(() => {
    (globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT =
      true;
    if (typeof HTMLDialogElement !== 'undefined') {
      HTMLDialogElement.prototype.showModal = function showModal() {
        this.setAttribute('open', '');
      };
      HTMLDialogElement.prototype.close = function close() {
        this.removeAttribute('open');
      };
    }
    container = document.createElement('div');
    document.body.appendChild(container);
    root = createRoot(container);
  });

  afterEach(() => {
    act(() => root.unmount());
    container.remove();
  });

  it('renders redacted structured log entries and opens context drawer', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
      const json = (body: unknown) =>
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      if (url.includes('/log-sources')) {
        return json({ items: [{ id: 'lsrc_01', projectId: 'prj_01', projectName: '核心网关' }] });
      }
      if (url.includes('/projects')) {
        return json({ items: [], total: 0, limit: 100, offset: 0 });
      }
      if (url.includes('/logs')) {
        return json({
          items: [
            {
              id: 'log_01',
              workspaceId: 'wks_log_01',
              projectId: 'prj_01',
              projectName: '核心网关',
              environment: 'production',
              service: 'api-gateway',
              level: 'error',
              message: 'upstream timeout postgres://root:[REDACTED]@pg.internal:5432/prod',
              traceId: 'trc_alpha_99',
              releaseVersion: '2.1.0',
              attrs: { api_key: '[REDACTED]', latencyMs: 482 },
              redacted: true,
              occurredAt: '2026-12-31T08:00:00Z',
              receivedAt: '2026-12-31T08:00:01Z',
            },
          ],
          total: 1,
          counts: { debug: 0, info: 0, warn: 0, error: 1, fatal: 0 },
          limit: 50,
          offset: 0,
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
            <LogCenterView />
          </QueryClientProvider>
        </ApiClientProvider>,
      );
    });

    await waitForText(container, 'trc_alpha_99');
    expect(container.textContent).toContain('已脱敏');
    expect(container.textContent).toContain('api-gateway');

    const logRow = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('trc_alpha_99'),
    );
    await act(async () => {
      logRow?.click();
    });
    await waitForText(container, '日志上下文详情');
    expect(container.textContent).toContain('482');
  });
});
