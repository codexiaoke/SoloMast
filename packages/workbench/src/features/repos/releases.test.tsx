// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest';
import {
  binary,
  capture,
  click,
  element,
  enter,
  headOid,
  mount,
  visible,
} from './render-repo-test';

const file = { id: 'f', filename: 'demo.zip', sizeBytes: 3, sha256: 'checksum', public: true };
const release = {
  id: 'v',
  title: '首版',
  tagName: 'v1',
  commitOid: headOid,
  tagState: 'matched',
  draft: true,
  prerelease: true,
  attachments: [file],
  createdAt: '2026-01-01',
};
afterEach(() => vi.restoreAllMocks());
it('creates a pinned draft and publishes without repinning the tag', async () => {
  const { write } = await mount('/repos/r/releases', {
    'GET /tags': { items: [{ name: 'v1' }] },
    'GET /releases': { items: [release] },
  });
  await click('新建版本');
  await visible('版本标签');
  enter('版本标签', 'v1');
  enter('标题', '首版');
  await click('保存草稿');
  expect(await write('/releases')).toEqual({
    draft: true,
    prerelease: false,
    title: '首版',
    tagName: 'v1',
    body: '',
  });
  await click('发布');
  expect(await write('/releases/v', 'PATCH')).toEqual({ draft: false });
});
it('sends raw bytes with a digest and private visibility by default', async () => {
  const { calls } = await mount('/repos/r/releases', { 'GET /releases': { items: [release] } });
  await visible('上传附件');
  const input = element<HTMLInputElement>('input[type=file]');
  const blob = await new Response('abc').blob();
  Object.defineProperty(input, 'files', { value: [Object.assign(blob, { name: 'demo.zip' })] });
  input.dispatchEvent(new Event('change', { bubbles: true }));
  await visible('公开可下载');
  expect(element<HTMLInputElement>('dialog input[type=checkbox]').checked).toBe(false);
  await click('开始上传');
  const req = await vi.waitFor(() => {
    const request = calls.find((r) => r.method === 'POST');
    if (!request) throw new Error(document.body.textContent ?? '');
    return request;
  });
  expect(req.headers.get('content-type')).toBe('application/octet-stream');
  expect(await req.clone().text()).toBe('abc');
  expect(Object.fromEntries(new URL(req.url).searchParams)).toEqual({
    filename: 'demo.zip',
    sizeBytes: '3',
    public: 'false',
    sha256: 'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad',
  });
});
it('filters private artifacts and drafts even on a malformed guest list, and downloads anonymously', async () => {
  const saved = capture();
  const { calls, cache } = await mount('/public/repos/w/demo?tab=releases', {
    'GET /releases': {
      items: [
        release,
        {
          ...release,
          id: 'pub',
          draft: false,
          title: '公开版本',
          tagState: 'drifted',
          body: '**说明**',
          attachments: [file, { ...file, id: 'private', filename: '内部.zip', public: false }],
        },
      ],
    },
    'GET /releases/pub/attachments/f': new Response(binary),
  });
  await visible('checksum');
  await visible('标签已漂移');
  expect(document.body.textContent).not.toMatch(/首版|内部.zip|上传附件|删除附件|新建版本|编辑/);
  await click('下载附件');
  await saved('demo.zip');
  expect(
    calls.every(
      (r) => r.method === 'GET' && r.credentials === 'omit' && r.url.includes('/public/'),
    ),
  ).toBe(true);
  const mutation = cache.getMutationCache().getAll()[0];
  expect(mutation?.options.meta).toEqual({ skipAuthRedirect: true });
  expect(mutation?.options.gcTime).toBe(0);
});
it('can edit notes without changing a published snapshot after tag deletion', async () => {
  const { write } = await mount('/repos/r/releases', {
    'GET /releases': { items: [{ ...release, draft: false, tagState: 'missing' }] },
  });
  await click('编辑');
  await visible('发布说明（Markdown）');
  enter('发布说明（Markdown）', 'fixes');
  await click('保存修改');
  expect(await write('/releases/v', 'PATCH')).toEqual({
    title: '首版',
    body: 'fixes',
    draft: false,
    prerelease: true,
  });
});
it('reports real upload progress without serializing the file or dropping SDK headers', async () => {
  const { uploadTransport } = await import('./pages/repo-releases/transfer');
  const { createApiClient, uploadGitAttachment } = await import('@solomast/api-client');
  const input = new File(['abc'], 'test.bin');
  const progress = vi.fn();
  const open = vi.spyOn(XMLHttpRequest.prototype, 'open').mockImplementation(() => {});
  const header = vi
    .spyOn(XMLHttpRequest.prototype, 'setRequestHeader')
    .mockImplementation(() => {});
  vi.spyOn(XMLHttpRequest.prototype, 'getResponseHeader').mockReturnValue('application/json');
  vi.spyOn(XMLHttpRequest.prototype, 'send').mockImplementation(function (
    this: XMLHttpRequest,
    body,
  ) {
    expect(body).toBe(input);
    expect(this.withCredentials).toBe(true);
    Object.defineProperties(this, {
      status: { value: 201 },
      responseText: { value: JSON.stringify(file) },
    });
    this.upload.dispatchEvent(new ProgressEvent('progress', { loaded: 2, total: 3 }));
    this.dispatchEvent(new Event('load'));
    this.dispatchEvent(new Event('loadend'));
  });
  const result = await uploadGitAttachment({
    client: createApiClient('https://panel.example'),
    path: { workspaceId: 'w', repositoryId: 'r', releaseId: 'v' },
    query: { filename: input.name, sha256: 'f'.repeat(64), sizeBytes: 3, public: false },
    body: input,
    fetch: uploadTransport(input, progress),
  });
  expect(result).toEqual(file);
  expect(open).toHaveBeenCalledWith('POST', expect.stringContaining('/releases/v/attachments?'));
  expect(header).toHaveBeenCalledWith('content-type', 'application/octet-stream');
  expect(progress).toHaveBeenCalledWith(2);
});
