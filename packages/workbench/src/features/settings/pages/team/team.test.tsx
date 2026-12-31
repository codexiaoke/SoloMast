// @vitest-environment jsdom

import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiClientProvider } from '../../../../core/api-context';
import { TeamManagementPage } from './index';

vi.mock('../../../../core/workspace-context', () => ({
  useWorkspace: () => ({
    workspace: { id: 'wks_team_01', name: '核心研发团队', kind: 'team' },
    workspaces: [
      {
        id: 'wks_personal_01',
        slug: 'personal',
        name: '个人工作台',
        kind: 'personal',
        role: 'owner',
      },
      {
        id: 'wks_team_01',
        slug: 'core-team',
        name: '核心研发团队',
        kind: 'team',
        role: 'owner',
      },
    ],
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

describe('TeamManagementPage', () => {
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

  it('renders team members, member groups, project RBAC preview, and super-admin accounts', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
      const json = (body: unknown) =>
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      if (url.includes('/members')) {
        return json({
          items: [
            {
              userId: 'usr_owner',
              username: 'xiaoke',
              displayName: 'Xiaoke',
              accountRole: 'super_admin',
              workspaceRole: 'owner',
              isActive: true,
              mustChangePassword: false,
              groupIds: [],
              joinedAt: '2026-12-31T00:00:00Z',
            },
            {
              userId: 'usr_alice',
              username: 'alice',
              displayName: 'Alice Dev',
              accountRole: 'member',
              workspaceRole: 'member',
              isActive: true,
              mustChangePassword: false,
              groupIds: ['grp_frontend'],
              joinedAt: '2026-12-31T01:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/invitations')) {
        return json({ items: [] });
      }
      if (url.includes('/groups')) {
        return json({
          items: [
            {
              id: 'grp_frontend',
              workspaceId: 'wks_team_01',
              name: '前端组',
              description: '负责 Web 控制台',
              memberUserIds: ['usr_alice'],
              assignedProjectCount: 1,
              createdAt: '2026-12-31T00:00:00Z',
              updatedAt: '2026-12-31T00:00:00Z',
            },
          ],
        });
      }
      if (url.includes('/projects/prj_01/access')) {
        return json({
          projectId: 'prj_01',
          visibility: 'members',
          assignments: [
            {
              id: 'pra_01',
              projectId: 'prj_01',
              subjectType: 'group',
              subjectId: 'grp_frontend',
              subjectLabel: '前端组',
              role: 'developer',
              grantedBy: 'usr_owner',
              createdAt: '2026-12-31T00:00:00Z',
            },
          ],
          overrides: [],
          roles: [
            {
              role: 'developer',
              label: '开发者',
              description: '代码与任务协作',
              permissions: ['project.read', 'project.git.write'],
            },
          ],
          permissions: [
            {
              key: 'project.deploy.prod',
              label: '生产发布与回滚',
              category: '敏感权限',
              sensitive: true,
              description: '生产上线',
            },
          ],
        });
      }
      if (url.includes('/projects')) {
        return json({
          items: [
            {
              id: 'prj_01',
              workspaceId: 'wks_team_01',
              name: 'SoloMast 主项目',
              slug: 'solomast',
              summary: '',
              stage: 'building',
              visibility: 'members',
              repoUrl: '',
              metadata: {},
              createdBy: 'usr_owner',
              createdAt: '2026-12-31T00:00:00Z',
              updatedAt: '2026-12-31T00:00:00Z',
            },
          ],
          total: 1,
          limit: 100,
          offset: 0,
        });
      }
      if (url.includes('/admin/users')) {
        return json({
          items: [
            {
              id: 'usr_owner',
              username: 'xiaoke',
              displayName: 'Xiaoke',
              role: 'super_admin',
              isActive: true,
              mustChangePassword: false,
              totpEnabled: true,
              workspaceCount: 2,
              activeSessionCount: 1,
              createdAt: '2026-12-31T00:00:00Z',
              updatedAt: '2026-12-31T00:00:00Z',
            },
          ],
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
            <TeamManagementPage />
          </QueryClientProvider>
        </ApiClientProvider>,
      );
    });

    await waitForText(container, 'Alice Dev');
    expect(container.textContent).toContain('核心研发团队');
    expect(container.textContent).toContain('生成一次性邀请链接');

    // Switch to Groups tab
    const buttons = Array.from(container.querySelectorAll('button'));
    const groupsBtn = buttons.find((b) => b.textContent?.trim() === '成员组');
    expect(groupsBtn).toBeTruthy();
    await act(async () => {
      groupsBtn?.click();
    });
    await waitForText(container, '前端组');

    // Switch to Project RBAC tab
    const rbacBtn = Array.from(container.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === '项目权限与预览',
    );
    await act(async () => {
      rbacBtn?.click();
    });
    await waitForText(container, '保存前权限预览');

    // Switch to Super-Admin Accounts tab
    const accountsBtn = Array.from(container.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === '面板账户（超管）',
    );
    await act(async () => {
      accountsBtn?.click();
    });
    await waitForText(container, '面板全部本地账户');
  });
});
