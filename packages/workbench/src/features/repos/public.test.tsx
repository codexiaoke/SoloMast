import { ApiClientError, createApiClient, type PublicGitRepository } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createMemoryHistory, createRouter, RouterProvider } from '@tanstack/react-router';
import { renderToReadableStream } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { ApiClientProvider } from '../../core/api-context';
import { rootRoute } from '../../routes/__root';
import { publicRepoRoute } from '../../routes/public-repo';
import { gitReader } from './api/reader';

const baseUrl = 'https://panel.example';
const scope = { mode: 'public', workspaceId: 'w', name: 'demo' } as const;
const repo: PublicGitRepository = {
  id: 'git_private_id',
  workspaceId: 'w',
  name: 'demo',
  defaultBranch: 'main',
  archived: false,
  description: '测试项目',
  homepage: 'https://solomast.dev',
  topics: ['self-hosted', 'go'],
  starCount: 7,
  forkCount: 2,
  clonePath: '/w/demo.git',
  createdAt: '',
  updatedAt: '',
};

async function portal(search: string, missing = false) {
  const client = createApiClient(baseUrl);
  const cache = new QueryClient({
    defaultOptions: { queries: { retry: false, retryOnMount: false } },
  });
  const reader = gitReader(client, scope);
  const ConsoleLayout = vi.fn(() => null);
  const router = createRouter({
    routeTree: rootRoute.addChildren([publicRepoRoute]),
    history: createMemoryHistory({ initialEntries: [`/public/repos/w/demo${search}`] }),
    context: { ConsoleLayout, registerUnauthorizedHandler: vi.fn() },
  });
  await router.load();
  if (missing) {
    await cache.prefetchQuery({
      ...reader.repository(),
      queryFn: () =>
        Promise.reject(
          new ApiClientError({ status: 404, code: 'NOT_FOUND', message: 'private details' }),
        ),
    });
  } else {
    cache.setQueryData(reader.repository().queryKey, repo);
    const person = { name: '作者', email: 'usr_hidden@example.com', when: '2026-12-01' };
    const commit = {
      oid: 'tip',
      subject: '创建文件',
      body: '',
      author: person,
      committer: person,
      parents: [],
    };
    cache.setQueryData(reader.commit('tip').queryKey, {
      commit,
      files: [],
      patch: '',
      truncated: false,
    });
    cache.setQueryData(reader.blame('tip', 'a.md').queryKey, {
      path: 'a.md',
      commitOid: 'tip',
      lines: [
        {
          authorName: '作者',
          authorTime: '2026-12-01',
          authorEmail: person.email,
          text: '追溯内容',
          origLine: 1,
          line: 1,
          commitOid: 'tip',
          summary: '创建文件',
        },
      ],
    });
    cache.setQueryData(reader.search('main', '测试').queryKey, {
      commitOid: 'tip',
      query: '测试',
      truncated: false,
      skippedBinary: false,
      matches: [{ line: 1, path: 'a.md', text: '测试命中' }],
    });
    cache.setQueryData(reader.tree('HEAD').queryKey, {
      path: '',
      commitOid: 'tip',
      entries: [
        { name: 'a.md', path: 'a.md', type: 'blob', oid: 'blob', mode: '100644', size: 12 },
      ],
    });
    cache.setQueryData(reader.blob('main', 'a.md').queryKey, {
      commitOid: 'tip',
      path: 'a.md',
      oid: 'blob',
      content: '# 总览',
      size: 8,
      binary: false,
      truncated: false,
    });
    cache.setQueryData(reader.branches().queryKey, {
      items: [
        {
          name: 'main',
          oid: 'tip',
          isDefault: true,
          subject: '测试提交',
          committedAt: '2026-12-01',
          ahead: 0,
          behind: 0,
        },
      ],
    });
  }
  const stream = await renderToReadableStream(
    <ApiClientProvider client={client} baseUrl={baseUrl}>
      <QueryClientProvider client={cache}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </ApiClientProvider>,
  );
  await stream.allReady;
  const markup = await new Response(stream).text();
  expect(ConsoleLayout).not.toHaveBeenCalled();
  cache.clear();
  return markup;
}
describe('anonymous repository boundary', () => {
  it('issues only anonymous GET requests through the generated SDK including archives', async () => {
    const client = createApiClient(baseUrl);
    const requests: Request[] = [];
    client.setConfig({
      fetch: async (input, init) => {
        const request = new Request(input, init);
        requests.push(request);
        return request.url.includes('/archives?')
          ? new Response(new Uint8Array([0, 255]))
          : Response.json({ items: [] });
      },
    });
    const reader = gitReader(client, scope);
    const cache = new QueryClient();
    await Promise.all([
      cache.fetchQuery(reader.repository()),
      cache.fetchQuery(reader.branches()),
      cache.fetchQuery(reader.tags()),
      cache.fetchQuery(reader.tree('main')),
      cache.fetchQuery(reader.blob('main', 'a #+b.md')),
      cache.fetchQuery(reader.commits({ ref: 'main', limit: 1 })),
      cache.fetchQuery(reader.commit('feat/a')),
      cache.fetchQuery(reader.compare({ base: 'a', head: 'b' })),
      cache.fetchQuery(reader.search('main', 'ab')),
      cache.fetchQuery(reader.blame('main', 'file')),
      cache.fetchQuery(reader.pulls()),
      cache.fetchQuery(reader.releases()),
    ]);
    const archive = await reader.archive('main', 'zip');
    expect(Array.from(new Uint8Array(await archive.arrayBuffer()))).toEqual([0, 255]);
    expect(requests).toHaveLength(15);
    expect(
      requests
        .filter((r) => r.url.includes('/pull-requests?'))
        .map((r) => new URL(r.url).searchParams.get('state'))
        .sort(),
    ).toEqual(['closed', 'merged', 'open']);
    for (const request of requests) {
      expect(request.method).toBe('GET');
      expect(request.credentials).toBe('omit');
      expect(request.url).toMatch(
        /^https:\/\/panel\.example\/api\/v1\/public\/repositories\/w\/demo/,
      );
    }
    expect(requests.some((r) => new URL(r.url).searchParams.get('path') === 'a #+b.md')).toBe(true);
    expect(requests.some((r) => r.url.endsWith('/commits/feat%2Fa'))).toBe(true);
    cache.clear();
  });
  it.each([
    ['', 'a.md'],
    ['?view=blob&path=a.md', '总览'],
    ['?view=blame&path=a.md', '追溯内容'],
    ['?tab=commits&commit=tip', '创建文件'],
    ['?q=测试', '<mark'],
    ['?tab=branches', '测试提交'],
    ['?tab=pulls', '合并请求'],
    ['?tab=releases', '版本发布'],
  ])('renders %s outside the console without write controls', async (search, content) => {
    const markup = await portal(search);
    expect(markup).toContain(content);
    expect(markup).toContain('登录工作台');
    expect(markup).not.toMatch(
      /usr_hidden|git_private_id|管理令牌|新建文件|上传文件|编辑|删除文件|主机节点|仓库设置|挑拣/,
    );
  });
  it('collapses private and missing repositories into the same neutral page', async () => {
    const html = await portal('', true);
    expect(html).toContain('仓库不存在或未公开');
    expect(html).not.toContain('private details');
  });
});
