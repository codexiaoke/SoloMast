// @vitest-environment jsdom
import { expect, it, vi } from 'vitest';
import { button, click, element, enter, mount, visible } from './render-repo-test';

const apps = '/api/v1/apps/solomast-git';
const status = {
  state: 'running',
  httpEnabled: true,
  sshEnabled: true,
  lfsEnabled: true,
  activeTransfers: 1,
};
it.each(['启动', '重启', '停止'])(
  'requires interruption consent for %s on a busy host',
  async (label) => {
    const { write, calls } = await mount(
      '/infrastructure?tab=apps',
      {
        [`GET ${apps}`]: status,
        [`GET ${apps}/diagnostics`]: {
          ...status,
          pendingPushes: 2,
          hooksHealthy: true,
          storageAvailableBytes: 20,
          storageTotalBytes: 100,
          gitVersion: 'git version 2.50',
          checkedAt: '2026-01-01',
        },
      },
      'super_admin',
    );
    await visible('git version 2.50');
    await visible('在途推送 2');
    await click(label);
    await visible('允许中断传输');
    expect(button(`确认${label}`).disabled).toBe(true);
    expect(calls.every((r) => r.method === 'GET')).toBe(true);
    element('dialog input[type=checkbox]').click();
    await click(`确认${label}`);
    expect(await write(`${apps}/operations`)).toEqual({
      action: label === '启动' ? 'start' : label === '重启' ? 'restart' : 'stop',
      confirmInterruption: true,
    });
  },
);
it.each([
  ['unconfigured', '未配置'],
  ['stopped', '已停止'],
])('does not request diagnostics for a %s host, including manual refresh', async (state, label) => {
  const { calls } = await mount(
    '/infrastructure?tab=apps',
    { [`GET ${apps}`]: { ...status, state, activeTransfers: 0 } },
    'super_admin',
  );
  await visible(label);
  await click('刷新状态');
  await vi.waitFor(() =>
    expect(calls.filter((r) => r.url.endsWith(apps)).length).toBeGreaterThan(1),
  );
  expect(calls.some((r) => r.url.endsWith('/diagnostics'))).toBe(false);
});
it('shows only basic service status to members', async () => {
  const { calls } = await mount('/infrastructure?tab=apps', { [`GET ${apps}`]: status });
  await visible('运行中');
  expect(document.body.textContent).not.toMatch(/重启|在途推送/);
  expect(calls.some((r) => r.url.endsWith('/diagnostics'))).toBe(false);
});
it('starts only successful previews and refreshes task state through cancellation and retry', async () => {
  const api = '/api/v1/workspaces/w/repository-imports';
  const sourceUrl = 'https://example.org/repo.git';
  const job = {
    importId: 'i',
    workspaceId: 'w',
    targetName: 'repo',
    sourceUrl,
    selectedBranches: ['main'],
    selectedTags: [],
    status: 'queued',
    updatedAt: '2026-01-01',
  };
  const { calls, write } = await mount('/repos/imports', {
    [`POST ${api}/preview`]: {
      items: [
        {
          preview: {
            sourceUrl,
            previewId: 'snapshot',
            defaultBranch: 'main',
            branches: [{}],
            tags: [],
          },
        },
        { errorCode: 'GIT_PROBE_FAILED' },
      ],
    },
    [`POST ${api}`]: { items: [{ importId: 'i' }] },
    [`GET ${api}`]: () => ({ items: [job] }),
    [`GET ${api}/i`]: () => job,
    [`POST ${api}/i/cancel`]: () => {
      job.status = 'canceled';
      return job;
    },
    [`POST ${api}/i/retry`]: () => {
      job.status = 'running';
      return job;
    },
  });
  await visible('探测远端');
  enter('远端 Git URL（每行一条，最多 20 条）', `${sourceUrl}\nhttps://example.org/unavailable`);
  await click('探测远端');
  await visible('GIT_PROBE_FAILED');
  enter('目标仓库名 1', 'copy');
  await click('开始迁入');
  expect(await write(api)).toEqual({
    items: [{ sourceUrl, previewId: 'snapshot', targetName: 'copy' }],
  });
  await visible('已提交 · copy');
  await click('任务详情');
  await vi.waitFor(() => expect(calls.some((r) => r.url.endsWith('/i'))).toBe(true));
  await click('取消迁入');
  await visible('已取消');
  await click('重试');
  await visible('拉取并校验中');
});
it('keeps other users and non-generic credentials out of remote authentication', async () => {
  const mine = {
    workspaceId: 'w',
    scope: 'personal',
    ownerUserId: 'usr_hidden',
    kind: 'generic',
    id: 'mine',
    name: '自己的密钥',
  };
  const { write } = await mount('/repos/imports', {
    'GET /api/v1/workspaces/w/secrets': {
      items: [
        mine,
        { ...mine, id: 'theirs', name: '无权使用', ownerUserId: 'other' },
        { ...mine, id: 'llm', kind: 'llm_api_key', name: '模型密钥' },
        { ...mine, id: 'shared', scope: 'workspace', name: '共享密钥' },
      ],
    },
  });
  await visible('探测远端');
  enter(
    '远端 Git URL（每行一条，最多 20 条）',
    'https://example.org/public.git\ngit@example.org:team/demo.git',
  );
  await visible('SSH 认证密钥');
  element('button[aria-label="SSH 认证密钥"]').click();
  await visible('自己的密钥');
  expect(document.body.textContent).not.toMatch(/无权使用|模型密钥|共享密钥/);
  element('button[role=option]:last-child').click();
  enter('SSH 主机指纹', 'SHA256:demo');
  await click('探测远端');
  expect(await write('/api/v1/workspaces/w/repository-imports/preview')).toEqual({
    items: [
      { sourceUrl: 'https://example.org/public.git' },
      {
        sourceUrl: 'git@example.org:team/demo.git',
        secretId: 'mine',
        sshHostFingerprint: 'SHA256:demo',
      },
    ],
  });
});
it('requires explicit external publication and validates the sync interval', async () => {
  const { write } = await mount('/repos/r/mirrors');
  await click('新建镜像');
  await click('拉取 Pull');
  await click('推送 Push');
  await visible('确认将所选引用');
  enter('远端 URL', 'https://example.org/repo.git');
  enter('同步间隔（分钟）', '4');
  await visible('定时同步填');
  expect(button('保存镜像').disabled).toBe(true);
  enter('同步间隔（分钟）', '5');
  enter('分支范围', 'main, stable');
  expect(button('保存镜像').disabled).toBe(true);
  element('dialog input[type=checkbox]:not(:checked)').click();
  await click('保存镜像');
  expect(await write('/mirrors')).toMatchObject({
    remoteUrl: 'https://example.org/repo.git',
    direction: 'push',
    confirmExternalPublish: true,
    allowedBranches: ['main', 'stable'],
    syncIntervalMinutes: 5,
  });
});
