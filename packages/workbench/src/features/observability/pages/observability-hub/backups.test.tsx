// @vitest-environment jsdom

import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiClientProvider } from '../../../../core/api-context';
import { BackupCenterView } from './sections/backup-center-view';

vi.mock('../../../../core/workspace-context', () => ({
  useWorkspace: () => ({
    workspace: { id: 'wks_bkp_01', name: '备份空间', kind: 'personal' },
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

describe('BackupCenterView', () => {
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

  it('renders verified backup snapshots and opens non-destructive restore preview', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
      const json = (body: unknown) =>
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      if (url.includes('/restore-preview')) {
        return json({
          backupId: 'wbkp_01',
          integrityOk: true,
          scope: 'workspace',
          redacted: true,
          sections: [{ section: 'projects', archiveCount: 2, liveCount: 3 }],
          warnings: ['本快照已按安全规则自动脱敏'],
          archiveSha256: 'b'.repeat(64),
        });
      }
      if (url.includes('/backup-schedule')) {
        return json({
          id: 'bsch_01',
          workspaceId: 'wks_bkp_01',
          enabled: true,
          intervalHours: 24,
          retentionCount: 14,
          includedSections: ['projects', 'work_items'],
          updatedAt: '2026-12-31T08:00:00Z',
        });
      }
      if (url.includes('/backups')) {
        return json({
          items: [
            {
              id: 'wbkp_01',
              workspaceId: 'wks_bkp_01',
              scope: 'workspace',
              label: '上线前保底快照',
              includedSections: ['projects', 'work_items'],
              status: 'verified',
              sizeBytes: 4096,
              sha256: 'b'.repeat(64),
              sectionCounts: { projects: 2, work_items: 8 },
              redacted: true,
              downloadUrl: '/api/v1/workspaces/wks_bkp_01/backups/wbkp_01/download',
              createdBy: 'usr_owner',
              createdAt: '2026-12-31T08:00:00Z',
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
            <BackupCenterView />
          </QueryClientProvider>
        </ApiClientProvider>,
      );
    });

    await waitForText(container, '上线前保底快照');
    expect(container.textContent).toContain('已校验');
    expect(container.textContent).toContain('定时策略：每 24 小时');

    const prevBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('恢复预演'),
    );
    await act(async () => {
      prevBtn?.click();
    });
    await waitForText(container, 'SHA-256 归档校验通过');
  });
});
