// @vitest-environment jsdom
import { expect, it } from 'vitest';
import {
  baseOid,
  button,
  click,
  element,
  enter,
  headOid,
  mount,
  visible,
} from './render-repo-test';

const hook = { id: 'h', targetUrl: 'https://example.org/hook', events: ['push'], active: true };
const conflict = Response.json(
  { code: 'WEBHOOK_CONFIG_CHANGED', message: 'changed' },
  { status: 409 },
);
it('subscribes, pings, inspects attempts and explains blocked retries', async () => {
  const { write } = await mount('/repos/r/webhooks', {
    'GET /webhooks': { items: [hook] },
    'GET /webhooks/h/deliveries': {
      items: [
        {
          id: 'd',
          status: 'failed',
          eventType: 'push',
          attempts: 3,
          lastStatusCode: 502,
          lastResponseSummary: 'gateway',
          durationMs: 125,
          updatedAt: '2026-01-01',
        },
      ],
    },
    'POST /webhooks/h/deliveries/d/retry': conflict,
  });
  await click('新建 Webhook');
  await visible('目标 URL');
  enter('目标 URL', hook.targetUrl);
  await click('保存订阅');
  expect(await write('/webhooks')).toEqual({
    targetUrl: hook.targetUrl,
    active: true,
    events: ['push'],
  });
  await click('测试 Ping');
  await write('/webhooks/h/ping');
  await visible('gateway');
  await visible('HTTP 502');
  await visible('尝试 3 次');
  await click('手动重试');
  await visible('订阅配置已变更');
});
it('preserves redacted URL parameters when changing events', async () => {
  const { write } = await mount('/repos/r/webhooks', { 'GET /webhooks': { items: [hook] } });
  await click('编辑');
  await visible('已隐藏查询参数');
  element('dialog input[type=checkbox]:not(:checked)').click();
  await click('保存订阅');
  expect(await write('/webhooks/h', 'PATCH')).toEqual({
    active: true,
    events: ['push', 'pull_request'],
  });
});
it.each(['webhooks', 'mirrors', 'backups'])('shows the admin boundary on %s', async (page) => {
  const { calls } = await mount(`/repos/r/${page}`, {
    'GET /grants': Response.json({ code: 'FORBIDDEN', message: 'denied' }, { status: 403 }),
  });
  await visible('需要仓库管理员权限');
  expect(calls.every((r) => r.method === 'GET')).toBe(true);
  expect(document.body.textContent).not.toMatch(/新建镜像|新建 Webhook|立即创建备份/);
});
const ref = { name: 'refs/heads/main', action: 'diverged', sourceOid: headOid, targetOid: baseOid };
const mirror = {
  id: 'm',
  enabled: true,
  direction: 'pull',
  remoteUrl: 'https://git.example.org/demo',
  status: 'paused',
  lastResult: {
    applied: [],
    missingLfs: [],
    reportDigest: 'digest',
    blocked: [ref, { ...ref, name: 'refs/heads/stable', blockedReason: 'protection_rule' }],
  },
};
it('binds force approval to the report and exact target, skipping protected refs', async () => {
  const { write } = await mount('/repos/r/mirrors', { 'GET /mirrors': { items: [mirror] } });
  await visible('分支保护禁止覆盖');
  expect(document.querySelectorAll('input[type=checkbox]')).toHaveLength(1);
  element('input[type=checkbox]').click();
  await click('强制同步所选引用');
  await visible('审批仅生效一次');
  await click('强制同步所选引用');
  expect(await write('/mirrors/m/sync')).toEqual({
    approvedReportDigest: 'digest',
    approvedForceRefs: { [ref.name]: baseOid },
  });
});
it('keeps the baseline and never directly deletes an active pull mirror', async () => {
  const { write, calls } = await mount('/repos/r/mirrors', { 'GET /mirrors': { items: [mirror] } });
  await visible('当前仓库处于拉取镜像只读模式');
  expect(document.body.textContent).not.toContain('删除镜像');
  await click('解除拉取镜像');
  await visible('保留已有同步基准');
  expect(calls.every((r) => r.method === 'GET')).toBe(true);
  await click('解除拉取镜像');
  expect(await write('/mirrors/m/detach')).toEqual({ deleteMirror: false });
});
it('rejects zero and fractional grace periods, then runs confirmed GC', async () => {
  const { write } = await mount('/repos/r/settings', {
    'GET /lfs/status': {
      lfsEnabled: true,
      objectCount: 4,
      totalBytes: 4096,
      missingObjects: [{ oid: 'missing-lfs', path: 'asset', commitOid: headOid, size: 1 }],
    },
    'POST /lfs/gc': { deletedObjects: 2, reclaimedBytes: 2048, retainedObjects: 2 },
  });
  await click('LFS 存储');
  await visible('missing-lfs');
  for (const text of ['0', '1.2', '-1', '8761']) {
    enter('宽限期（小时）', text);
    await visible('请输入 1 至 8760 的整数');
    expect(button('执行垃圾回收').disabled).toBe(true);
  }
  enter('宽限期（小时）', '1');
  await click('执行垃圾回收');
  await click('确认回收');
  expect(await write('/lfs/gc')).toEqual({ graceHours: 1 });
  await visible('已回收 2 个对象');
});
