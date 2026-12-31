// @vitest-environment jsdom
import { expect, it, vi } from 'vitest';
import { matchesBranch } from './api/management';
import {
  baseOid,
  button,
  click,
  element,
  enter,
  headOid,
  mount,
  repo,
  visible,
} from './render-repo-test';

const branches = '/repos/r/branches';
const settings = '/repos/r/settings';
const denied = Response.json({ code: 'GIT_PERMISSION_DENIED', message: 'denied' }, { status: 403 });
const refs = {
  'GET /branches': { items: [{ name: 'fix', oid: headOid, committedAt: '2026-01-01' }] },
  'GET /tags': {
    items: [{ name: 'v1', oid: headOid, targetOid: baseOid, annotated: true, message: '首次发布' }],
  },
};

it.each([
  ['分支', '/branches', 'fix'],
  ['标签', '/tags', 'v1'],
])('deletes %s only after confirmation with the unpeeled oid', async (kind, path, name) => {
  const { write, calls } = await mount(branches, refs);
  await click(`删除${kind}`);
  await visible(`确认删除${kind}`);
  expect(calls.some((r) => r.method === 'DELETE')).toBe(false);
  await click(`删除${kind}`);
  expect(await write(path, 'DELETE')).toEqual({ name, expectedOid: headOid });
});

it('offers regular actions after both admin probes deny access, with server denial surfaced', async () => {
  const { calls } = await mount(branches, {
    ...refs,
    'GET /mirrors': denied,
    'GET /grants': denied,
    'POST /branches': denied,
  });
  await click('新建分支');
  await visible('分支名');
  expect(document.body.textContent).not.toContain('设为默认');
  enter('分支名', 'feature/test');
  await click('创建');
  await visible('当前账号没有操作权限');
  expect(calls.some((r) => r.url.endsWith('/protection-rules'))).toBe(false);
});

it('blocks protected branch deletion and matches literal and recursive patterns', async () => {
  expect(matchesBranch('release/*', 'release/2/patch')).toBe(false);
  expect(matchesBranch('**/release/**', 'release/2/patch')).toBe(true);
  expect(matchesBranch('v1.0', 'v1x0')).toBe(false);
  await mount(branches, {
    ...refs,
    'GET /protection-rules': { items: [{ pattern: 'f*', denyDelete: true }] },
  });
  await visible('受保护');
  expect(document.body.textContent).not.toContain('删除分支');
});

it('creates an annotated tag against the selected target', async () => {
  const { write } = await mount(branches, refs);
  await click('新建标签');
  await visible('附注消息');
  enter('标签名', 'v2');
  enter('来源版本', headOid);
  enter('附注消息（留空创建轻量标签）', '新版');
  await click('创建');
  expect(await write('/tags')).toMatchObject({
    name: 'v2',
    targetRef: headOid,
    annotated: true,
    message: '新版',
  });
});

it('requires a fresh upstream preview, pins the fork tip and invalidates history', async () => {
  const { cache, write } = await mount('/repos/r/forks', {
    'GET ': { ...repo, forkParentRepositoryId: 'up' },
    'POST /fork-sync/preview': {
      status: 'fast_forward',
      branch: 'main',
      forkOid: baseOid,
      upstreamOid: headOid,
    },
    'POST /fork-sync': { resultOid: headOid },
  });
  cache.setQueryData(['w', 'repos', 'r', 'commits'], []);
  await click('检查上游更新');
  await visible('落后于上游');
  expect(await write('/fork-sync/preview')).toEqual({ branch: 'main' });
  await click('执行同步');
  expect(await write('/fork-sync')).toEqual({ branch: 'main', expectedForkOid: baseOid });
  await visible('同步完成');
  expect(cache.getQueryState(['w', 'repos', 'r', 'commits'])?.isInvalidated).toBe(true);
});

it('requires explicit publication of repository history', async () => {
  const { write, calls } = await mount(settings);
  await click('切换为公开');
  await visible('公开后完整提交历史');
  expect(button('确认公开').disabled).toBe(true);
  expect(calls.some((r) => r.method === 'PATCH')).toBe(false);
  element('dialog input[type=checkbox]').click();
  await click('确认公开');
  expect(await write('', 'PATCH')).toEqual({ visibility: 'public', confirmPublicHistory: true });
});

it('discards the token on close without writing plaintext into the mutation or query cache', async () => {
  const token = 'only-once-secret';
  const { cache, write } = await mount(settings, {
    'POST /credentials': { token, credential: { id: 'cred' } },
  });
  await click('访问凭证');
  await click('签发 HTTPS 令牌');
  await click('签发');
  expect(await write('/credentials')).toEqual({
    kind: 'token',
    writable: false,
    expiresInHours: 720,
  });
  await visible(token);
  expect(
    JSON.stringify(
      cache
        .getMutationCache()
        .getAll()
        .map((m) => m.state),
    ),
  ).not.toContain(token);
  expect(JSON.stringify(cache.getQueriesData({}))).not.toContain(token);
  await click('已保存，关闭');
  await vi.waitFor(() => expect(document.body.textContent).not.toContain(token));
  await click('签发 HTTPS 令牌');
  await visible('有效期');
  expect(document.body.textContent).not.toContain(token);
});

it('previews deletion and requires the exact repository name', async () => {
  const { write } = await mount(settings, {
    'GET /delete-preview': { name: 'demo', activeCredentialCount: 2, statsAvailable: false },
  });
  await click('归档与删除');
  await click('删除仓库');
  await visible('2 个有效凭证');
  enter('输入仓库名 demo 确认', 'Demo');
  expect(button('确认删除').disabled).toBe(true);
  enter('输入仓库名 demo 确认', 'demo');
  await click('确认删除');
  expect(await write('', 'DELETE')).toEqual({ confirmName: 'demo' });
});

it('limits grant management to admins and sends explicit extra actions', async () => {
  const { write } = await mount(settings);
  await click('成员授权');
  await click('新增授权');
  await visible('用户 ID');
  enter('用户 ID', 'usr_member');
  element('button[aria-label="成员角色"]').click();
  await click('开发者');
  element('dialog label:last-child input[type=checkbox]').click();
  await click('授权');
  expect(await write('/grants')).toMatchObject({
    userId: 'usr_member',
    role: 'developer',
    extraActions: ['admin'],
    sourceKind: 'direct',
  });
});
it('validates approval bounds and preserves spaces in check names', async () => {
  const { write } = await mount(settings);
  await click('分支保护');
  await click('新建规则');
  await visible('分支匹配模式');
  enter('所需批准人数', '21');
  await visible('请输入 0 到 20 的整数');
  expect(button('保存规则').disabled).toBe(true);
  enter('所需批准人数', '2');
  enter('必需检查项（每行一个）', 'unit tests\nbuild');
  await click('保存规则');
  expect(await write('/protection-rules')).toMatchObject({
    requiredApprovals: 2,
    requiredChecks: ['unit tests', 'build'],
    denyDelete: true,
  });
});
it('recovers deleted metadata only from the trash listing', async () => {
  const { write, calls } = await mount(settings, {
    'GET ': Response.json({ code: 'NOT_FOUND', message: 'missing' }, { status: 404 }),
    'GET /api/v1/workspaces/w/repositories': { items: [{ ...repo, deletedAt: '2026-01-01' }] },
  });
  await click('恢复仓库');
  expect(calls.some((r) => r.url.includes('includeDeleted=true'))).toBe(true);
  await write('/restore');
});
