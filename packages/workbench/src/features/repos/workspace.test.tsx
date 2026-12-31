import {
  ApiClientError,
  applyGitWebCommit,
  createApiClient,
  type GitRepository,
} from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createMemoryHistory, createRouter, Outlet, RouterProvider } from '@tanstack/react-router';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { ApiClientProvider } from '../../core/api-context';
import { rootRoute } from '../../routes/__root';
import { repoDetailRoute } from '../../routes/repo-detail';
import { webCommit } from './api/commit';
import { gitReader, workspaceScope } from './api/reader';
import { errorText } from './components/common';

vi.mock('../../core/workspace-context', async (original) => ({
  ...(await original<typeof import('../../core/workspace-context')>()),
  useWorkspace: () => ({ workspace: { id: 'w' }, user: { id: 'user', role: 'member' } }),
}));

const baseUrl = 'https://panel.example';
const repo: GitRepository = {
  workspaceId: 'w',
  id: 'r',
  name: 'demo',
  defaultBranch: 'main',
  visibility: 'private',
  state: 'ready',
  description: '',
  homepage: '',
  topics: [],
  starCount: 0,
  starred: false,
  forkCount: 0,
  clonePath: '/w/demo.git',
  setupHints: { clonePath: '/w/demo.git', firstPush: 'git push -u origin HEAD:refs/heads/main' },
  createdAt: '',
  updatedAt: '',
  allowPrivateFork: false,
};
const scope = workspaceScope(repo);
async function renderRepo({
  archived,
  mirror,
  writable,
  empty,
  ref = 'main',
}: {
  archived?: boolean;
  mirror?: boolean;
  writable?: boolean;
  empty?: boolean;
  ref?: string;
}) {
  const client = createApiClient(baseUrl);
  const cache = new QueryClient({
    defaultOptions: { queries: { retry: false, retryOnMount: false } },
  });
  const reader = gitReader(client, scope);
  const router = createRouter({
    routeTree: rootRoute.addChildren([repoDetailRoute]),
    history: createMemoryHistory({ initialEntries: [`/repos/r?ref=${ref}`] }),
    context: { ConsoleLayout: Outlet, registerUnauthorizedHandler: vi.fn() },
  });
  await router.load();
  cache.setQueryData(reader.repository().queryKey, {
    ...repo,
    archivedAt: archived ? '2026-01-01' : undefined,
  });
  cache.setQueryData([...reader.key, 'pull-mirror'], {
    items: mirror ? [{ direction: 'pull', enabled: true }] : [],
  });
  cache.setQueryData([...reader.key, 'grants', 'user'], {
    items: writable ? [] : [{ userId: 'user', role: 'viewer' }],
  });
  cache.setQueryData(reader.branches().queryKey, {
    items: empty
      ? []
      : [
          {
            name: 'main',
            oid: 'tip',
            isDefault: true,
            subject: '提交',
            committedAt: '2026-12-01',
            ahead: 0,
            behind: 0,
          },
        ],
  });
  if (empty) {
    await cache.prefetchQuery({
      ...reader.tree('HEAD'),
      queryFn: () =>
        Promise.reject(
          new ApiClientError({ code: 'EMPTY_REPOSITORY', status: 404, message: 'empty' }),
        ),
    });
  }
  const html = renderToStaticMarkup(
    <ApiClientProvider baseUrl={baseUrl} client={client}>
      <QueryClientProvider client={cache}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </ApiClientProvider>,
  );
  cache.clear();
  return html;
}

describe('workspace repository controls', () => {
  it('shows a first-push guide and permits the initial README without inventing a tip', async () => {
    const html = await renderRepo({ writable: true, empty: true });
    expect(html).toContain('git init -b main');
    expect(html).toContain('新建 README');
    expect(html).toContain('上传文件');
  });
  it.each([
    { archived: true, writable: true },
    { mirror: true, writable: true },
    { writable: false },
    { writable: true, ref: 'refs/tags/v1' },
  ])('suppresses writes for %o', async (options) => {
    const html = await renderRepo(options);
    expect(html).toContain('搜索仓库代码');
    expect(html).not.toMatch(/新建文件|上传文件|新建 README/);
  });
  it('reports a stale branch from the SDK without retrying a write', async () => {
    const client = createApiClient(baseUrl);
    const calls: Request[] = [];
    client.setConfig({
      fetch: async (input, init) => {
        calls.push(new Request(input, init));
        return Response.json({ code: 'REF_CHANGED', message: 'stale tip' }, { status: 409 });
      },
    });
    const body = webCommit(
      { kind: 'create', path: 'a', head: 'old' },
      'main',
      'a',
      'content',
      'message',
    );
    const result = await applyGitWebCommit({ client, path: scope, body }).catch(errorText);
    expect(result).toContain('分支已更新');
    expect(calls).toHaveLength(1);
    expect(calls[0]?.url).toBe('https://panel.example/api/v1/workspaces/w/repositories/r/commits');
    expect(await calls[0]?.json()).toMatchObject({ expectedHeadOid: 'old', branch: 'main' });
  });
});
