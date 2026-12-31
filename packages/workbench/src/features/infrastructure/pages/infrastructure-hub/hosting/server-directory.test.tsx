// @vitest-environment jsdom
import { type AppStoreIndex, createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';
import { ApiClientProvider } from '../../../../../core/api-context';
import { Editor } from './editor';
import { RuntimeEditor, runtimeDefaults } from './runtime-editor';
import { initialSpec } from './website-model';

vi.mock('../../../../../core/workspace-context', () => ({
  useWorkspace: () => ({ workspace: { id: 'workspace' } }),
}));
vi.mock('../../../../projects', () => ({ useProjectsList: () => ({ data: [] }) }));
vi.mock('../apps/template-code', () => ({ TemplateCode: () => null }));

const input = (name: string) =>
  document.querySelector<HTMLInputElement>(`input[aria-label="${name}"]`);
function button(name: string, scope: ParentNode = document) {
  const match = Array.from(scope.querySelectorAll('button')).find(
    (el) => el.getAttribute('aria-label') === name || el.textContent?.trim() === name,
  );
  if (!match) throw Error(`Missing button: ${name}`);
  return match;
}
const picker = () => document.querySelector<HTMLDialogElement>('dialog[aria-label^="选择"]');
async function withEditor(
  kind: 'site' | 'runtime',
  run: (calls: unknown[]) => Promise<void>,
  mode: 'full' | 'restricted' | 'offline' | 'insecure' | 'headless' = 'full',
) {
  const client = createApiClient('https://panel.example');
  const calls: unknown[] = [];
  const full = mode !== 'restricted' && mode !== 'headless';
  const apps: AppStoreIndex = {
    sources: [],
    instances: [],
    devices: ['host', 'other'].map((id) => ({
      id,
      name: id,
      online: mode !== 'offline',
      allowed: full,
      docker: false,
      system: 'linux',
      arch: 'arm64',
      available: 0,
      free: 0,
    })),
  };
  const folder = (name: string) => ({ name, value: 'dir', allowed: true });
  client.setConfig({
    fetch: async (input, init) => {
      const req = new Request(input, init);
      if (req.url.endsWith('/devices'))
        return Response.json({
          secure: mode !== 'insecure',
          items: apps.devices.map((d) => ({
            ...d,
            host: d.name,
            hostingMode: full ? 'full' : 'restricted',
            rootAccess: full,
            restrictedRoot:
              mode === 'headless' ? '/home/test/.config/solomast/device-files' : undefined,
          })),
        });
      const body = await req.json();
      calls.push(body);
      if (req.url.endsWith('/hosting')) return Response.json({ id: 'site', state: 'draft' });
      expect(req.url).toContain('/devices/host/actions');
      if (body.target === '/var/www/missing') return Response.json({}, { status: 403 });
      return Response.json({
        rows:
          body.target === '/var/www'
            ? [
                folder('blog'),
                folder('missing'),
                folder('.hidden'),
                folder('bad path'),
                folder('../escape'),
                { ...folder('blocked'), allowed: false },
                { ...folder('index.html'), value: 'file' },
              ]
            : body.target === '/var/www/blog'
              ? [folder('dist')]
              : body.target === '' || body.target === '/srv/solomast'
                ? [folder('app')]
                : [],
      });
    },
  });
  const node = document.createElement('div');
  document.body.append(node);
  const root = createRoot(node);
  const cache = new QueryClient();
  const original = HTMLDialogElement.prototype.showModal;
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  const props = { apps, items: [], close: vi.fn() };
  try {
    root.render(
      <ApiClientProvider client={client} baseUrl="https://panel.example">
        <QueryClientProvider client={cache}>
          {kind === 'site' ? (
            <Editor
              {...props}
              initial={{ ...initialSpec('sites', 'host', []), hosts: ['example.com'] }}
            />
          ) : (
            <RuntimeEditor {...props} initial={runtimeDefaults('node', 'host')} />
          )}
        </QueryClientProvider>
      </ApiClientProvider>,
    );
    if (kind === 'site') await vi.waitFor(() => button('服务器目录').click());
    await vi.waitFor(() => button('选择目录'));
    await run(calls);
  } finally {
    root.unmount();
    cache.clear();
    node.remove();
    HTMLDialogElement.prototype.showModal = original;
  }
}
it('browses only allowed directories, handles an inaccessible child and saves the confirmed path', async () => {
  await withEditor('site', async (calls) => {
    expect(calls).toEqual([]);
    button('选择目录').click();
    await vi.waitFor(() => button('blog'));
    expect(button('选择当前目录').disabled).toBe(true);
    expect(picker()?.textContent).not.toMatch(/hidden|bad path|escape|blocked|index.html/);
    button('missing').click();
    await vi.waitFor(() => expect(picker()?.textContent).toContain('无法读取'));
    expect(button('选择当前目录').disabled).toBe(true);
    button('上一级').click();
    await vi.waitFor(() => button('blog').click());
    await vi.waitFor(() => button('dist').click());
    await vi.waitFor(() => expect(button('选择当前目录').disabled).toBe(false));
    button('选择当前目录').click();
    await vi.waitFor(() => expect(input('网站目录')?.value).toBe('/var/www/blog/dist'));
    expect(calls).toEqual(
      ['/var/www', '/var/www/missing', '/var/www', '/var/www/blog', '/var/www/blog/dist'].map(
        (target) => ({ action: 'files', rootAccess: true, target }),
      ),
    );
    button('选择目录').click();
    await vi.waitFor(() => expect(picker()?.textContent).toContain('/var/www/blog/dist'));
    button('/srv/solomast').click();
    await vi.waitFor(() => button('app'));
    button('取消', picker() as HTMLDialogElement).click();
    await vi.waitFor(() => expect(picker()).toBeNull());
    expect(input('网站目录')?.value).toBe('/var/www/blog/dist');
    button('保存配置').click();
    await vi.waitFor(() =>
      expect(calls.at(-1)).toMatchObject({
        action: 'save',
        spec: { directory: '/var/www/blog/dist', deviceId: 'host', content: '' },
      }),
    );
  });
});
it('maps restricted file requests to relative paths, then clears a selection on changing servers', async () => {
  await withEditor(
    'runtime',
    async (calls) => {
      button('选择目录').click();
      await vi.waitFor(() => button('app'));
      expect(picker()?.textContent).not.toContain('/var/www');
      button('app').click();
      await vi.waitFor(() => expect(button('选择当前目录').disabled).toBe(false));
      button('选择当前目录').click();
      await vi.waitFor(() => expect(input('运行目录')?.value).toBe('/srv/solomast/app'));
      expect(calls).toEqual(
        ['', 'app'].map((target) => ({ action: 'files', rootAccess: false, target })),
      );
      button('服务器').click();
      await vi.waitFor(() => {
        const other = Array.from(
          document.querySelectorAll<HTMLButtonElement>('[role="option"]'),
        ).find((option) => option.querySelector('span')?.textContent === 'other');
        expect(other).toBeDefined();
        other?.click();
      });
      await vi.waitFor(() => expect(input('运行目录')?.value).toBe(''));
    },
    'restricted',
  );
});
it('allows manual paths offline and never lists files over an insecure connection', async () => {
  await withEditor(
    'site',
    async (calls) => {
      expect(button('选择目录').disabled).toBe(true);
      expect(input('网站目录')?.disabled).toBe(false);
      expect(calls).toEqual([]);
    },
    'offline',
  );
  await withEditor(
    'site',
    async (calls) => {
      button('选择目录').click();
      await vi.waitFor(() => expect(picker()?.textContent).toContain('HTTPS'));
      expect(calls).toEqual([]);
    },
    'insecure',
  );
});

it('does not present the headless file grant as a deployment directory', async () => {
  await withEditor(
    'site',
    async (calls) => {
      button('选择目录').click();
      await vi.waitFor(() => expect(picker()?.textContent).toContain('未授权部署目录'));
      expect(calls).toEqual([]);
    },
    'headless',
  );
});
