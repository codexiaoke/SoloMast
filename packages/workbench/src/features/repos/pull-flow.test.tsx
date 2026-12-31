// @vitest-environment jsdom
import { expect, it, vi } from 'vitest';
import {
  baseOid,
  button,
  click,
  element,
  enter,
  gate,
  headOid,
  mount,
  pull,
  repo,
  visible,
} from './render-repo-test';

const detail = '/repos/r/pulls?pr=3';
const path = '/pull-requests/3';
it.each([
  ['批准', 'approved'],
  ['要求修改', 'changes_requested'],
])(
  'pins %s to the displayed head and requires a fresh review after REF_CHANGED',
  async (label, state) => {
    const { write, calls } = await mount(detail, {
      'POST /pull-requests/3/reviews': Response.json(
        { code: 'REF_CHANGED', message: 'changed' },
        { status: 409 },
      ),
    });
    await visible('请求正文');
    await click('评审与检查');
    await visible('提交评审');
    element('button[aria-label="评审结论"]').click();
    await click(label);
    await click('提交评审');
    expect(await write(`${path}/reviews`)).toMatchObject({ expectedHeadOid: headOid, state });
    await visible('源分支已推进');
    await click('刷新并重审');
    await write(`${path}/refresh`);
    await visible('变更文件');
    expect(calls.filter((r) => r.method === 'POST')).toHaveLength(2);
  },
);

it('requires publication consent for a private fork and routes to the created request', async () => {
  const { router, write } = await mount('/repos/r/pulls', {
    'GET ': { ...repo, visibility: 'public' },
    'GET /forks': { items: [{ ...repo, id: 'fork', name: 'private-fork' }] },
    'POST /pull-requests': pull,
  });
  await click('+ 新建合并请求');
  await visible('源仓库 →');
  element('button[aria-label="源仓库"]').click();
  await click('private-fork → demo');
  await visible('即使来源私有');
  enter('源分支', 'fix');
  enter('标题', '修复测试');
  expect(button('创建合并请求').disabled).toBe(true);
  element('dialog .repo-well input[type=checkbox]').click();
  await click('创建合并请求');
  expect(await write('/pull-requests')).toMatchObject({
    sourceRepositoryId: 'fork',
    sourceWorkspaceId: 'w',
    sourceBranch: 'fix',
    targetBranch: 'main',
    confirmPublicContribution: true,
  });
  await vi.waitFor(() => expect(router.state.location.search).toMatchObject({ pr: 3 }));
});

it('blocks conflicts, then checks strategy-specific gates before merging both exact refs', async () => {
  const { write, cache } = await mount(detail);
  await visible('可以合并');
  const key = ['w', 'repos', 'r', 'mergeability', 3, headOid, baseOid, 'merge'];
  cache.setQueryData(key, {
    ...gate,
    mergeable: false,
    conflictFiles: ['conflict.ts'],
    policyDecision: { allowed: false, violations: [{ code: 'MERGE_CONFLICT' }] },
  });
  await visible('conflict.ts');
  expect(button('执行合并').disabled).toBe(true);
  element('button[aria-label="合并策略"]').click();
  await click('压缩合并');
  await click('执行合并');
  expect(await write(`${path}/merge`)).toMatchObject({
    strategy: 'squash',
    expectedHeadOid: headOid,
    expectedBaseOid: baseOid,
  });
});

it('uses a reversal proposal by default and explains unsupported rebase reversals', async () => {
  const { write } = await mount(detail, {
    'GET /pull-requests/3': { ...pull, state: 'merged', mergeCommitOid: headOid },
    'POST /pull-requests/3/revert': Response.json(
      { code: 'REVERT_MULTI_COMMIT_UNSUPPORTED', message: 'unsupported' },
      { status: 409 },
    ),
  });
  await click('撤销此次合并');
  await click('确认撤销');
  expect(await write(`${path}/revert`)).toMatchObject({ createPullRequest: true });
  await visible('逐个撤销');
});

it('pins a deleted-line comment to the left side and returns to discussion', async () => {
  const { write } = await mount(detail);
  await click('文件变更');
  await visible('变更文件');
  element('button[aria-label="添加行内评论 a.ts:4"]').click();
  await visible('发表评论');
  enter('讨论内容', '请保留');
  await click('发表评论');
  expect(await write(`${path}/threads`)).toMatchObject({
    path: 'a.ts',
    line: 4,
    side: 'left',
    body: '请保留',
    expectedHeadOid: headOid,
  });
  await visible('发起讨论');
});

it('keeps anonymous details, threads, diffs and reviews isolated even for overfull responses', async () => {
  const { calls, cache } = await mount('/public/repos/w/demo?tab=pulls&pr=3', {
    'GET /pull-requests/3/threads': {
      items: [
        {
          id: 'usr_hidden',
          comments: [{ body: '公开回复', authorId: 'usr_hidden', createdAt: '2026-01-01' }],
        },
      ],
    },
    'GET /pull-requests/3/reviews': {
      items: [
        {
          headOid,
          body: '公开评审',
          state: 'approved',
          reviewerId: 'usr_hidden',
          createdAt: '2026-01-01',
        },
      ],
    },
  });
  await visible('公开回复');
  expect(document.body.innerHTML).not.toMatch(
    /usr_hidden|编辑|发起讨论|合并条件|刷新分支|解决讨论/,
  );
  await click('文件变更');
  await visible('变更文件');
  expect(document.body.innerHTML).not.toContain('行内评论');
  await click('评审与检查');
  await visible('公开评审');
  expect(document.body.innerHTML).not.toMatch(/usr_hidden|驳回评审|提交评审|登记检查/);
  expect(calls).toHaveLength(5);
  for (const request of calls) {
    expect(request.credentials).toBe('omit');
    expect(request.method).toBe('GET');
    expect(request.url).toContain('/public/repositories/w/demo');
  }
  for (const q of cache.getQueryCache().getAll()) {
    expect(q.queryKey.slice(0, 4)).toEqual(['public', 'repos', 'w', 'demo']);
    expect(q.meta?.skipAuthRedirect).toBe(true);
    expect(q.gcTime).toBe(0);
  }
});

it('rejects draft details without loading discussions for guests', async () => {
  const { calls, cache } = await mount('/public/repos/w/demo?tab=pulls&pr=3', {
    'GET /pull-requests/3': { ...pull, state: 'draft' },
  });
  await visible('不存在或未公开');
  expect(document.body.textContent).not.toContain(pull.title);
  expect(calls).toHaveLength(2);
  expect(cache.getQueryData(['public', 'repos', 'w', 'demo', 'pull', 3])).toBeUndefined();
});
it('filters the workspace inbox and links to the selected pull', async () => {
  const { calls } = await mount('/repos/pulls', {
    'GET /api/v1/workspaces/w/repositories': { items: [repo] },
    'GET /pull-requests': { items: [pull] },
  });
  await visible(pull.title);
  expect(element<HTMLAnchorElement>('a').href).toContain('/repos/r/pulls?pr=3');
  await click('草稿');
  await vi.waitFor(() => expect(calls.some((r) => r.url.includes('state=draft'))).toBe(true));
  enter('搜索合并请求', 'no match');
  await visible('暂无匹配');
});
