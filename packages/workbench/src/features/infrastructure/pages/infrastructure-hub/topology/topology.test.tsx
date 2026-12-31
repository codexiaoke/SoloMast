// @vitest-environment jsdom
import { createApiClient, type TopologyNode, type TopologySnapshot } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createRoot } from 'react-dom/client';
import { afterEach, expect, it, vi } from 'vitest';
import { ApiClientProvider } from '../../../../../core/api-context';
import { InfrastructureHubPage } from '..';

const navigate = vi.hoisted(() => vi.fn());
vi.mock('@tanstack/react-router', async (original) => ({
  ...(await original<typeof import('@tanstack/react-router')>()),
  useNavigate: () => navigate,
}));
vi.mock('../../../../../core/workspace-context', () => ({
  useWorkspace: () => ({ workspace: { id: 'workspace' } }),
}));

const node = (id: string, label: string, kind: string, state: string): TopologyNode => ({
  id,
  label,
  kind,
  state,
  environment: '',
  updatedAt: '',
  manual: false,
  pending: false,
});
const binding = { version: 2, verifiedAt: '2026-12-02T05:20:00Z', manualId: '' };
const graph: TopologySnapshot = {
  nodes: [
    node('dev', '家庭节点', 'device', 'offline'),
    node('app', '商城后端', 'app', 'running'),
    node('site', '商城入口', 'site', 'running'),
    node('backup', '归档库', 'database', 'unknown'),
  ],
  edges: [
    { ...binding, consumerId: 'site', providerId: 'app', source: 'ingress', relation: 'usesApp' },
    { ...binding, consumerId: 'app', providerId: 'dev', source: 'appstore', relation: 'runsOn' },
    {
      ...binding,
      consumerId: 'dev',
      providerId: 'backup',
      source: 'manual',
      relation: 'optional',
      manualId: 'link1',
    },
  ],
  dependencies: [],
  dependents: ['site', 'app'],
  incomplete: false,
};
const dialog = HTMLDialogElement.prototype;
const { showModal, close } = dialog;
let clean: () => void;
afterEach(() => {
  clean();
  navigate.mockClear();
  Object.assign(dialog, { showModal, close });
});

function render(focus?: string, error?: string) {
  const client = createApiClient('https://panel.example');
  const requests: string[] = [];
  const changes: unknown[] = [];
  client.setConfig({
    fetch: async (input, init) => {
      const req = new Request(input, init);
      requests.push(req.url);
      if (error) return Response.json({ code: error, message: 'private' }, { status: 403 });
      if (req.method === 'POST') {
        changes.push(await req.json());
        return Response.json({ id: 'new' });
      }
      return Response.json(graph);
    },
  });
  dialog.showModal = function () {
    this.open = true;
  };
  dialog.close = function () {
    this.open = false;
  };
  const container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  const cache = new QueryClient();
  clean = () => {
    root.unmount();
    cache.clear();
    container.remove();
  };
  root.render(
    <ApiClientProvider baseUrl="https://panel.example" client={client}>
      <QueryClientProvider client={cache}>
        <InfrastructureHubPage initialTab="topology" resource={focus} />
      </QueryClientProvider>
    </ApiClientProvider>,
  );
  return { requests, changes };
}

async function click(text: string, selector = 'button') {
  const button = await vi.waitFor(() => {
    const match = Array.from(document.querySelectorAll<HTMLButtonElement>(selector)).find(
      (b) => !b.disabled && b.textContent?.includes(text),
    );
    if (!match) throw Error(`Missing button: ${text}`);
    return match;
  });
  button.click();
}

it('opens a device from its route and traces the impact without declaring an outage', async () => {
  const { requests, changes } = render('dev');
  await vi.waitFor(() =>
    expect(document.body.textContent).toContain('商城入口 → 商城后端 → 家庭节点'),
  );
  expect(requests[0]).toMatch(/\/api\/v1\/workspaces\/workspace\/topology\?focus=dev$/);
  expect(document.body.textContent).toContain('服务是否中断仍需核实');
  expect(document.querySelectorAll('svg[aria-label="资源依赖关系"] > path')).toHaveLength(3);
  await click('直接关系');
  await vi.waitFor(() => expect(document.body.textContent).toContain('应用商店 v2'));
  expect(
    [...document.querySelectorAll('button')].filter((b) => b.textContent === '解除关联'),
  ).toHaveLength(1);
  await click('解除关联');
  await click('解除关联', 'button[type="submit"]');
  await vi.waitFor(() => expect(changes).toEqual([{ action: 'unlink', id: 'link1' }]));
  expect(requests.filter((r) => r.endsWith('focus=dev'))).toHaveLength(2);
});

it('routes a card to the selected resource and switches to the list', async () => {
  render();
  await click('商城入口', 'button[aria-pressed]');
  expect(navigate).toHaveBeenCalledWith({
    to: '/infrastructure',
    search: { tab: 'topology', resource: 'site' },
  });
  await click('资源列表');
  await vi.waitFor(() =>
    expect(document.querySelector('svg[aria-label="资源依赖关系"]')).toBeNull(),
  );
  expect(document.body.textContent).toContain('商城后端');
});

it('saves an external resource without sending other resource fields', async () => {
  const { changes } = render();
  await click('登记外部资源');
  const input = await vi.waitFor(() => {
    const el = document.querySelector('input[aria-label="资源名称"]');
    if (!el) throw Error('Missing name field');
    return el;
  });
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(
    input,
    ' 商城主库 ',
  );
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await click('登记外部资源', 'button[type="submit"]');
  await vi.waitFor(() =>
    expect(changes).toEqual([{ action: 'register', kind: 'database', label: '商城主库' }]),
  );
  await vi.waitFor(() =>
    expect(navigate).toHaveBeenCalledWith({
      to: '/infrastructure',
      search: { tab: 'topology', resource: 'new' },
    }),
  );
});

it('uses the selected resource as the consumer and allows a non-blocking relationship', async () => {
  const { changes } = render('site');
  await click('添加关联');
  await click('请选择', 'button[aria-label="提供方"]');
  await click('归档库', 'button[role="option"]');
  await click('运行依赖', 'button[aria-label="关系"]');
  await click('普通关联', 'button[role="option"]');
  await click('添加关联', 'button[type="submit"]');
  await vi.waitFor(() =>
    expect(changes).toEqual([
      { action: 'link', consumerId: 'site', providerId: 'backup', relation: 'related' },
    ]),
  );
});

it('explains restricted access without exposing controls or internal messages', async () => {
  render(undefined, 'DEVICE_OWNER_REQUIRED');
  await vi.waitFor(() =>
    expect(document.querySelector('[role=alert]')?.textContent).toContain('超级管理员'),
  );
  expect(document.body.textContent).not.toContain('登记外部资源');
  expect(document.body.textContent).not.toContain('private');
});

it('keeps the focused resource visible when a narrow viewport replaces the desktop layout', async () => {
  let notify = () => {};
  let observed: HTMLElement | undefined;
  const disconnect = vi.fn();
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(callback: () => void) {
        notify = callback;
      }
      observe(target: HTMLElement) {
        observed = target;
      }
      disconnect = disconnect;
    },
  );
  try {
    render('dev');
    await vi.waitFor(() =>
      expect(document.querySelector('button[aria-pressed="true"]')).toBeTruthy(),
    );
    const selected = document.querySelector<HTMLElement>('button[aria-pressed="true"]');
    if (!observed || !selected) throw Error('Missing graph resize observation');
    const viewport = observed;
    Object.defineProperty(viewport, 'clientWidth', { value: 350, configurable: true });
    viewport.scrollLeft = 0;
    notify();
    await vi.waitFor(() => {
      const left = Number.parseFloat(selected.style.left) - viewport.scrollLeft;
      expect(left).toBeGreaterThanOrEqual(0);
      expect(left + Number.parseFloat(selected.style.width)).toBeLessThanOrEqual(350);
    });
    await click('资源列表');
    await vi.waitFor(() => expect(disconnect).toHaveBeenCalled());
  } finally {
    vi.unstubAllGlobals();
  }
});
