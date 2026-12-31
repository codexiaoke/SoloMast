// @vitest-environment jsdom

import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiClientProvider } from '../../../../core/api-context';
import { DistributionCenterPage } from './index';

vi.mock('../../../../core/workspace-context', () => ({
  useWorkspace: () => ({
    workspace: { id: 'wks_test_01', name: '个人工作台', kind: 'personal' },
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

describe('DistributionCenterPage', () => {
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

  it('renders distribution apps, releases, artifact files, and update simulator tab', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
      const json = (body: unknown) =>
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      if (url.includes('/distributions/dapp_01/releases')) {
        return json({
          items: [
            {
              id: 'drel_01',
              appId: 'dapp_01',
              version: '1.2.0',
              channel: 'stable',
              status: 'published',
              rolloutPercent: 50,
              mandatory: false,
              releaseNotes: '性能优化与稳定性修复',
              files: [
                {
                  id: 'dfil_01',
                  releaseId: 'drel_01',
                  platform: 'macos',
                  arch: 'arm64',
                  filename: 'SoloMast-1.2.0-arm64.dmg',
                  sizeBytes: 1048576,
                  sha256: 'a'.repeat(64),
                  downloadCount: 12,
                  downloadUrl:
                    '/api/v1/public/distributions/solomast-desktop/files/dfil_01/download',
                  createdAt: '2026-12-31T00:00:00Z',
                },
              ],
              publishedAt: '2026-12-31T00:00:00Z',
              createdAt: '2026-12-31T00:00:00Z',
              updatedAt: '2026-12-31T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/distributions')) {
        return json({
          items: [
            {
              id: 'dapp_01',
              workspaceId: 'wks_test_01',
              projectId: 'prj_01',
              name: 'SoloMast Desktop',
              slug: 'solomast-desktop',
              summary: '桌面控制台客户端',
              defaultChannel: 'stable',
              publicEnabled: true,
              releaseCount: 1,
              latestVersion: '1.2.0',
              totalDownloads: 12,
              createdAt: '2026-12-31T00:00:00Z',
              updatedAt: '2026-12-31T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/projects')) {
        return json({ items: [], total: 0, limit: 100, offset: 0 });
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
            <DistributionCenterPage />
          </QueryClientProvider>
        </ApiClientProvider>,
      );
    });

    await waitForText(container, 'SoloMast-1.2.0-arm64.dmg');
    expect(container.textContent).toContain('SoloMast Desktop');
    expect(container.textContent).toContain('灰度 50%');

    const updaterBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('自动更新测试与接入'),
    );
    await act(async () => {
      updaterBtn?.click();
    });
    await waitForText(container, '自动更新检查地址');
  });
});
