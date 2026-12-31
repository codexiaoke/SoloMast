// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest';
import {
  baseOid,
  binary,
  button,
  capture,
  click,
  enter,
  headOid,
  mount,
  repo,
  visible,
} from './render-repo-test';

afterEach(() => vi.restoreAllMocks());
const verification = {
  valid: true,
  fsckPassed: true,
  errors: [],
  checksumMatches: true,
  refCount: 1,
  sampledBlobCount: 2,
};
const backup = {
  id: 'b',
  status: 'ready',
  verification,
  triggerKind: 'manual',
  sizeBytes: 100,
  createdAt: '2026-01-01',
  manifest: { refs: [], attachments: [], lfsObjects: [] },
};
const preview = {
  overwrite: true,
  backupId: 'b',
  targetRepositoryId: 'r',
  previewToken: 'opaque-preview',
  addedRefs: [],
  removedRefs: [],
  updatedRefs: [{ name: 'refs/heads/main', currentOid: baseOid, backupOid: headOid }],
};
const fixtures = {
  'GET /backups': { items: [backup] },
  'GET /backup-schedule': { enabled: true, intervalHours: 24, retainCount: 7 },
  'POST /backups/b/restore-preview': preview,
  'POST /backups/b/restore': repo,
};
it('verifies a backup, exports real bytes, then requires the current name and exact preview token', async () => {
  const saved = capture();
  const { write, calls } = await mount('/repos/r/backups', {
    ...fixtures,
    'GET /export': new Response(binary),
    'POST /backups/b/verify': { ...verification, sampledBlobCount: 17 },
  });
  await click('完整性校验演练');
  await visible('抽检 17 个文件');
  await click('导出标准仓库包 (.tar.gz)');
  await saved('demo.tar.gz');
  await click('恢复');
  await click('恢复为新私有仓库');
  await click('覆盖当前仓库');
  await click('预演恢复');
  expect(await write('/backups/b/restore-preview')).toEqual({ overwrite: true });
  await visible('refs/heads/main');
  expect(button('确认覆盖').disabled).toBe(true);
  expect(calls.some((r) => r.url.endsWith('/restore'))).toBe(false);
  enter('输入当前仓库名 demo 确认覆盖', 'demo');
  await click('确认覆盖');
  expect(await write('/backups/b/restore')).toEqual({
    overwrite: true,
    confirmName: 'demo',
    confirmOverwrite: true,
    previewToken: preview.previewToken,
  });
  await visible('查看恢复后的仓库');
});
it('allows only a new private target on pull mirrors and omits the overwrite token', async () => {
  const { write } = await mount('/repos/r/backups', {
    ...fixtures,
    'GET /mirrors': { items: [{ direction: 'pull', enabled: true }] },
    'POST /backups/b/restore-preview': { ...preview, overwrite: false },
  });
  await click('恢复');
  await visible('拉取镜像仓库不支持覆盖恢复');
  enter('新仓库名', 'copy');
  await click('预演恢复');
  const body = { overwrite: false, targetName: 'copy' };
  expect(await write('/backups/b/restore-preview')).toEqual(body);
  await click('确认恢复');
  expect(await write('/backups/b/restore')).toEqual(body);
});
it('blocks an overwrite when the live attachment differs from the manifest', async () => {
  const { calls } = await mount('/repos/r/backups', {
    ...fixtures,
    'GET /releases': {
      items: [
        {
          tagName: 'v1',
          attachments: [{ id: 'f', filename: 'assets.zip', sha256: 'abc', sizeBytes: 10 }],
        },
      ],
    },
  });
  await click('恢复');
  await click('恢复为新私有仓库');
  await click('覆盖当前仓库');
  await click('预演恢复');
  await visible('无法覆盖');
  await visible('assets.zip');
  enter('输入当前仓库名 demo 确认覆盖', 'demo');
  expect(button('确认覆盖').disabled).toBe(true);
  expect(calls.some((r) => r.url.endsWith('/restore'))).toBe(false);
});
it('validates and persists retention limits', async () => {
  const { write } = await mount('/repos/r/backups', fixtures);
  await visible('定时备份策略');
  enter('保留份数', '0');
  await visible('请输入 1 至 100 的整数');
  expect(button('保存策略').disabled).toBe(true);
  enter('保留份数', '3');
  await click('保存策略');
  expect(await write('/backup-schedule', 'PUT')).toEqual({
    enabled: true,
    intervalHours: 24,
    retainCount: 3,
  });
});
