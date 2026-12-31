// @vitest-environment jsdom
import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';
import { ApiClientProvider } from '../../../../../core/api-context';
import { covered, orderError } from './certificate-model';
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
async function withWebsites(
  run: (calls: unknown[]) => Promise<void>,
  records: unknown[] = [],
  view: 'sites' | 'certificates' = 'sites',
) {
  const devices = records.length
    ? [{ id: 'host', name: 'server', online: true, allowed: true, docker: true }]
    : [];
  const client = createApiClient('https://panel.example');
  const calls: unknown[] = [];
  client.setConfig({
    fetch: async (input, init) => {
      const req = new Request(input, init);
      if (req.method === 'POST') {
        const body = await req.json();
        calls.push(body);
        if (body.action === 'issue') {
          records.push({
            id: 'cert',
            state: 'saved',
            revision: 2,
            applied: 0,
            spec: {
              kind: 'certificate',
              name: 'example.com',
              type: 'acme',
              hosts: ['example.com', 'www.example.com'],
              issuer: 'Test CA',
              expires: '2099-01-01',
            },
          });
          return Response.json({ state: 'issued', id: 'cert', text: '', history: [] });
        }
        return Response.json({
          state: calls.length === 1 ? 'draft' : 'running',
          id:
            body.spec?.kind === 'acmeAccount'
              ? 'account'
              : body.spec?.kind === 'certificate'
                ? 'cert'
                : 'site',
          text: '',
          history: [],
        });
      }
      if (req.url.endsWith('/hosting')) return Response.json({ records });
      return Response.json({ sources: [], instances: [], devices });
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
          <Websites view={view} />
        </QueryClientProvider>
      </ApiClientProvider>,
    );
    await run(calls);
  } finally {
    HTMLDialogElement.prototype.showModal = previous;
    root.unmount();
    cache.clear();
    node.remove();
  }
}

it('opens the real site drawer, switches source, adds a route and saves without a host', async () => {
  await withWebsites(async (calls) => {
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
  });
});

it('uses the managed account directly for both names and publishes the saved revision', async () => {
  await withWebsites(
    async (calls) => {
      await vi.waitFor(() => expect(button('创建网站').disabled).toBe(false));
      button('创建网站').click();
      await vi.waitFor(() => button('网站类型').click());
      await vi.waitFor(() => button('反向代理').click());
      await vi.waitFor(() => update('代理目标', 'http://127.0.0.1:8000'));
      update('主域名或 IPv4', 'example.com');
      button('添加域名').click();
      await vi.waitFor(() => update('域名 2', 'www.example.com'));
      button('启用 HTTPS').click();
      await vi.waitFor(() => button('申请免费证书').click());
      await vi.waitFor(() => button('同意并申请'));
      expect(document.body.textContent).toContain('一张证书覆盖 2 个域名');
      expect(document.querySelector('[aria-label="ACME 账户邮箱"]')).toBeNull();
      expect(document.body.textContent).toContain('Let’s Encrypt 服务条款');
      expect(calls).toEqual([]);
      button('同意并申请').click();
      await vi.waitFor(() => expect(document.body.textContent).toContain('Test CA'));
      expect(calls).toHaveLength(2);
      expect(calls[0]).not.toHaveProperty('spec.accountId');
      expect(calls[0]).not.toHaveProperty('spec.acmeEmail');
      button('保存并发布').click();
      await vi.waitFor(() =>
        expect(calls).toEqual([
          expect.objectContaining({
            action: 'save',
            spec: expect.objectContaining({
              kind: 'certificate',
              type: 'acme',
              acmeTerms: true,
              hosts: ['example.com', 'www.example.com'],
              validation: 'http',
              validationDeviceId: 'host',
              autoRenew: true,
            }),
          }),
          { action: 'issue', id: 'cert', revision: 1 },
          expect.objectContaining({
            action: 'save',
            spec: expect.objectContaining({
              kind: 'site',
              hosts: ['example.com', 'www.example.com'],
              tls: 'certificate',
              certificateId: 'cert',
              forceHttps: true,
              target: 'http://127.0.0.1:8000',
            }),
          }),
          { action: 'apply', id: 'site', revision: 1 },
        ]),
      );
    },
    [
      {
        id: 'gw',
        state: 'running',
        revision: 1,
        applied: 1,
        spec: initialSpec('gateways', 'host', []),
      },
    ],
  );
});

it('lists the applied certificate and confirms renewal against the live names with a draft pending', async () => {
  await withWebsites(
    async (calls) => {
      await vi.waitFor(() => button('立即续签').click());
      await vi.waitFor(() =>
        expect(document.body.textContent).toContain('将为已发布的 example.com、www.example.com'),
      );
      expect(document.body.textContent).not.toContain('draft.example.com');
      const confirm = Array.from(
        document.querySelectorAll<HTMLButtonElement>('dialog button'),
      ).find((b) => b.textContent === '立即续签');
      expect(confirm).toBeDefined();
      confirm?.click();
      await vi.waitFor(() =>
        expect(calls).toEqual([{ action: 'renew', id: 'site', revision: 2, version: 0 }]),
      );
    },
    [
      {
        id: 'site',
        state: 'running',
        revision: 2,
        applied: 1,
        tlsRenew: true,
        tlsExpires: '2027-03-15T01:00:00Z',
        tlsHosts: ['example.com', 'www.example.com'],
        spec: {
          kind: 'site',
          name: 'demo',
          deviceId: 'host',
          hosts: ['draft.example.com'],
          tls: 'acme',
        },
      },
    ],
    'certificates',
  );
});

it('rejects local addresses and repeated names for public issuance and discards disabled ACME options', () => {
  const site = {
    ...initialSpec('sites', 'host', []),
    hosts: ['127.0.0.1'],
    tls: 'acme',
    acmeEmail: 'admin@example.com',
    acmeTerms: true,
    autoRenew: true,
  };
  expect(webError(normalize(site))).toContain('公网域名');
  expect(
    webError(
      normalize({ ...site, name: 'public', hosts: ['1.1.1.1'], type: 'static', content: 'demo' }),
    ),
  ).toBe('');
  expect(orderError(['demo.example.com', '1.1.1.1'], 'http')).toBe('');
  expect(orderError(['1.1.1.1'], 'manual')).toContain('HTTP');
  expect(orderError(['*.1.1.1.1'], 'dns')).toContain('HTTP');
  expect(orderError(['10.1.2.3'], 'http')).toContain('公网');
  expect(webError(normalize({ ...site, hosts: ['example.com', 'EXAMPLE.COM'] }))).toContain('重复');
  expect(siteUrl({ ...site, hosts: ['example.com'] })).toBe('https://example.com');
  const http = normalize({ ...site, tls: 'off' });
  for (const key of ['autoRenew', 'acmeTerms', 'acmeEmail']) expect(http).not.toHaveProperty(key);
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

it('shows separate certificate tasks and resumes the exact pending manual order', async () => {
  await withWebsites(
    async (calls) => {
      await vi.waitFor(() => button('申请证书'));
      for (const label of ['上传证书', '自签证书', 'DNS 账户', '高级设置'])
        expect(button(label)).toBeTruthy();
      expect(document.body.textContent).not.toContain('draft-only.example.org');
      button('继续验证').click();
      await vi.waitFor(() =>
        expect(document.body.textContent).toContain('_acme-challenge.example.org'),
      );
      expect(document.body.textContent).toContain('token-value');
      button('验证并签发').click();
      await vi.waitFor(() =>
        expect(calls).toEqual([{ action: 'verify', id: 'shared', revision: 4 }]),
      );
    },
    [
      {
        id: 'shared',
        revision: 4,
        state: 'pending',
        tlsState: 'pendingDNS',
        challenges: ['_acme-challenge.example.org token-value'],
        spec: {
          kind: 'certificate',
          type: 'acme',
          validation: 'manual',
          hosts: ['*.example.org'],
          name: 'wildcard',
        },
      },
      {
        id: 'draft',
        applied: 0,
        state: 'draft',
        spec: { kind: 'site', tls: 'acme', name: 'draft-only.example.org' },
      },
    ],
    'certificates',
  );
});
it('matches wildcard SANs at exactly one level and limits wildcard issuance to DNS', () => {
  const cert = { kind: 'certificate', name: 'one', hosts: ['*.example.org'] };
  expect(covered(cert, ['api.example.org', 'www.example.org'])).toBe(true);
  expect(covered(cert, ['example.org'])).toBe(false);
  expect(covered(cert, ['a.b.example.org'])).toBe(false);
  expect(orderError(cert.hosts, 'http')).toContain('DNS');
  expect(orderError(cert.hosts, 'manual')).toBe('');
});

it('keeps custom accounts opt-in and sends the chosen account for a manual DNS order', async () => {
  const account = {
    id: 'custom',
    revision: 1,
    state: 'saved',
    spec: { kind: 'acmeAccount', name: 'ops@example.com' },
  };
  await withWebsites(
    async (calls) => {
      await vi.waitFor(() => button('申请证书').click());
      await vi.waitFor(() => update('主域名', '*.example.com'));
      expect(button('同意并申请')).toBeTruthy();
      button('DNS 手动解析').click();
      await vi.waitFor(() => button('高级选项').click());
      await vi.waitFor(() => button('ACME 账户').click());
      await vi.waitFor(() => button('ops@example.com').click());
      await vi.waitFor(() => button('提交申请').click());
      await vi.waitFor(() =>
        expect(calls[0]).toMatchObject({
          action: 'save',
          spec: { type: 'acme', accountId: 'custom', validation: 'manual', autoRenew: false },
        }),
      );
      expect(calls[0]).not.toHaveProperty('spec.acmeTerms');
    },
    [account],
    'certificates',
  );
});
