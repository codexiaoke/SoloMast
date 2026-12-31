// @vitest-environment jsdom
import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';
import { ApiClientProvider } from '../../../../../core/api-context';
import { recordHost } from './dns-dialog';
import {
  addresses,
  expiryText,
  fillTemplate,
  initialSpec,
  normalize,
  siteUrl,
  usesAsset,
  webError,
} from './website-model';
import { Websites } from './websites';

vi.mock('../../../../../core/workspace-context', () => ({
  useWorkspace: () => ({ workspace: { id: 'workspace' } }),
}));
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => vi.fn() }));
vi.mock('../../../../projects', () => ({ useProjectsList: () => ({ data: [] }) }));
vi.mock('../apps/template-code', async (original) => ({
  ...(await original<typeof import('../apps/template-code')>()),
  TemplateCode: () => null,
}));

it('resolves published ports without returning UDP or container-only ports', () => {
  const i = {
    current: {
      compose: `services:\n  web:\n    image: nginx:alpine\n    ports: ["127.0.0.1:\${PORT}:80","9000:9090/udp"]`,
      params: { PORT: '8721' },
    },
  };
  expect(addresses(i)).toEqual([{ id: 'http://127.0.0.1:8721', label: 'web · 127.0.0.1:8721' }]);
});
it('distinguishes gateway listener ports from the target and checks host bindings', () => {
  const g = initialSpec('gateways', 'host', []);
  expect(g.engine).toEqual('openresty');
  const web = normalize({
    ...initialSpec('sites', 'host', []),
    type: 'proxy',
    target: 'http://127.0.0.1:8090',
    hosts: ['EXAMPLE.COM, www.example.com'],
  });
  expect(webError(web)).toBe('');
  expect(web.name).toBe('example.com');
  expect(siteUrl(web, { ...g, port: 1010 })).toBe('http://example.com:1010');
  expect(webError({ ...web, tls: 'certificate' })).toContain('证书');
  expect(fillTemplate('<h1>{{ title }}</h1>', { title: '<hi>' })).toEqual('<h1>&lt;hi&gt;</h1>');
});
function button(label: string) {
  const el = Array.from(document.querySelectorAll('button')).find(
    (i) => i.textContent?.trim() === label || i.getAttribute('aria-label') === label,
  );
  if (!el) throw Error(`missing ${label}`);
  return el;
}
function update(label: string, value: string) {
  const el = document.querySelector(`input[aria-label="${label}"]`);
  if (!el) throw Error(`missing ${label}`);
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(el, value);
  el.dispatchEvent(new Event('input', { bubbles: true }));
}
it('opens the real site drawer, switches source, adds a route and saves without a host', async () => {
  const client = createApiClient('https://panel.example');
  const calls: unknown[] = [];
  client.setConfig({
    fetch: async (input, init) => {
      const req = new Request(input, init);
      if (req.method === 'POST') {
        calls.push(await req.json());
        return Response.json({ state: 'draft', id: 'site', text: '', history: [] });
      }
      if (req.url.endsWith('/hosting')) return Response.json({ records: [] });
      return Response.json({ sources: [], instances: [], devices: [] });
    },
  });
  const node = document.createElement('div');
  document.body.append(node);
  const cache = new QueryClient();
  const root = createRoot(node);
  const previous = HTMLDialogElement.prototype.showModal;
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  try {
    root.render(
      <ApiClientProvider client={client} baseUrl="https://panel.example">
        <QueryClientProvider client={cache}>
          <Websites view="sites" />
        </QueryClientProvider>
      </ApiClientProvider>,
    );
    await vi.waitFor(() => expect(button('创建网站').disabled).toBe(false));
    button('创建网站').click();
    await vi.waitFor(() => button('网站类型').click());
    await vi.waitFor(() => button('反向代理').click());
    await vi.waitFor(() => update('代理目标', 'http://127.0.0.1:8000'));
    update('主域名或 IPv4', 'demo.test');
    button('添加域名').click();
    await vi.waitFor(() => update('域名 2', 'api.demo.test'));
    button('设为主域名').click();
    await vi.waitFor(() =>
      expect(
        document.querySelector<HTMLInputElement>('input[aria-label="主域名或 IPv4"]')?.value,
      ).toBe('api.demo.test'),
    );
    const paste = new Event('paste', { bubbles: true, cancelable: true });
    Object.defineProperty(paste, 'clipboardData', {
      value: { getData: () => 'www.demo.test,old.demo.test' },
    });
    document.querySelector('input[aria-label="域名 2"]')?.dispatchEvent(paste);
    await vi.waitFor(() => button('移除域名 4').click());
    button('路由与性能').click();
    await vi.waitFor(() => button('＋ 添加规则').click());
    await vi.waitFor(() => update('路径前缀', '/api'));
    update('目标服务', 'http://127.0.0.1:9123');
    button('保存配置').click();
    await vi.waitFor(() =>
      expect(calls).toEqual([
        expect.objectContaining({
          action: 'save',
          spec: expect.objectContaining({
            name: 'api.demo.test',
            hosts: ['api.demo.test', 'demo.test', 'www.demo.test'],
            type: 'proxy',
            target: 'http://127.0.0.1:8000',
            routes: [{ path: '/api', target: 'http://127.0.0.1:9123', strip: false }],
          }),
        }),
      ]),
    );
  } finally {
    HTMLDialogElement.prototype.showModal = previous;
    root.unmount();
    cache.clear();
    node.remove();
  }
});

it('keeps relative and fully qualified DNS records in the registered zone', () => {
  expect(recordHost('@', 'demo.test')).toBe('demo.test');
  expect(recordHost('api.svc', 'demo.test')).toBe('api.svc.demo.test');
  expect(recordHost('API.demo.test.', 'demo.test')).toBe('api.demo.test');
  expect(recordHost('otherdemo.test', 'demo.test')).toBe('otherdemo.test.demo.test');
});

it('associates exact zones and flags separate certificate and domain deadlines', () => {
  const site = { kind: 'site', name: 'demo', hosts: ['api.demo.test'], certificateId: 'cert' };
  expect(usesAsset(site, 'zone', { kind: 'domain', name: 'demo.test' })).toBe(true);
  expect(usesAsset(site, 'zone', { kind: 'domain', name: 'emo.test' })).toBe(false);
  expect(usesAsset(site, 'cert', { kind: 'certificate', name: 'TLS' })).toBe(true);
  expect(usesAsset(site, 'other', { kind: 'certificate', name: 'TLS' })).toBe(false);
  const today = new Date(2026, 11, 31, 15);
  expect(expiryText('2026-12-30', today)).toBe('已过期');
  expect(expiryText('2026-12-31', today)).toBe('今天到期');
  expect(expiryText('2027-01-01', today)).toBe('剩余 1 天');
});
