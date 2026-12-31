// @vitest-environment jsdom
import { createApiClient, type DriftItem, type DriftSnapshot } from '@solomast/api-client';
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

const checkedAt = '2026-12-31T16:33:00Z';
const item: DriftItem = {
  id: 'drf_one',
  name: 'Redis',
  kind: 'docker',
  policy: 'assist',
  state: 'changed',
  expected: 'always',
  actual: 'no',
  expectedPorts: '',
  actualPorts: '',
  confirmed: 'always',
  failures: 0,
  version: 1,
  revision: 3,
  protected: false,
  writable: true,
  focus: 'app_redis',
  history: [],
  project: '商城',
  environment: 'prod',
  startHour: 0,
  endHour: 0,
  foundAt: checkedAt,
  checkedAt,
};
const dialog = HTMLDialogElement.prototype;
const { showModal, close } = dialog;
let cleanup: () => void;
afterEach(() => {
  cleanup();
  navigate.mockClear();
  Object.assign(dialog, { showModal, close });
});

function render(i: DriftItem, conflict = false, resource?: string) {
  const client = createApiClient('https://panel.example');
  const requests: string[] = [];
  const changes: unknown[] = [];
  const state: DriftSnapshot = {
    hosts: [
      {
        deviceId: 'dev_edge',
        name: '家庭服务器',
        online: true,
        allowed: true,
        enabled: false,
        issue: '',
        checkedAt,
        items: [i],
      },
    ],
  };
  client.setConfig({
    fetch: async (input, init) => {
      const req = new Request(input, init);
      requests.push(req.url);
      if (req.method === 'POST') {
        changes.push(await req.json());
        if (conflict)
          return Response.json({ code: 'DRIFT_CHANGED', message: 'private' }, { status: 409 });
      }
      return Response.json(state);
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
  cleanup = () => {
    root.unmount();
    cache.clear();
    container.remove();
  };
  root.render(
    <ApiClientProvider baseUrl="https://panel.example" client={client}>
      <QueryClientProvider client={cache}>
        <InfrastructureHubPage initialTab="drift" resource={resource} />
      </QueryClientProvider>
    </ApiClientProvider>,
  );
  return { changes, requests };
}
async function click(title: string) {
  const btn = await vi.waitFor(() => {
    const b = [...document.querySelectorAll('button')].find(
      (v) => v.textContent === title && !v.disabled,
    );
    if (!b) throw Error(`No button ${title}`);
    return b;
  });
  btn.click();
}

it('previews a single restore and sends only the reviewed revision', async () => {
  const { changes, requests } = render(item);
  await click('查看详情');
  expect(requests[0]).toMatch(/\/api\/v1\/workspaces\/workspace\/drift$/);
  await click('预演恢复');
  await vi.waitFor(() => expect(document.body.textContent).toContain('不会启动、停止或重建容器'));
  expect(changes).toHaveLength(0);
  await click('确认恢复');
  await vi.waitFor(() =>
    expect(changes).toEqual([
      { deviceId: 'dev_edge', id: 'drf_one', revision: 3, action: 'restore' },
    ]),
  );
});
it('keeps an external discovery unowned until explicitly enrolled', async () => {
  const { changes } = render({
    ...item,
    focus: 'dev_edge',
    state: 'candidate',
    version: 0,
    expected: '',
    confirmed: '',
    writable: false,
  });
  await click('查看发现');
  await click('查看设备拓扑');
  expect(navigate).toHaveBeenCalledWith({
    to: '/infrastructure',
    search: { tab: 'topology', resource: 'dev_edge' },
  });
  expect(changes).toHaveLength(0);
  expect(document.body.textContent).not.toContain('预演恢复');
  await click('纳入配置管理');
  await vi.waitFor(() =>
    expect(changes).toEqual([
      { deviceId: 'dev_edge', id: 'drf_one', revision: 3, action: 'enroll' },
    ]),
  );
});
it('reloads stale decisions without repeating or leaking the error', async () => {
  const { requests, changes } = render(item, true);
  await click('查看详情');
  await click('采纳实际值');
  await vi.waitFor(() => expect(document.body.textContent).toContain('资源或权限已变化'));
  expect(requests).toHaveLength(3);
  expect(changes).toHaveLength(1);
  expect(document.body.textContent).not.toContain('private');
});
it('withholds device actions for unverified records', async () => {
  render({ ...item, state: 'unknown', writable: false });
  await click('查看详情');
  await vi.waitFor(() => expect(document.body.textContent).toContain('当前读数无法核实'));
  expect(document.body.textContent).not.toMatch(/采纳实际值|确认恢复|保存策略/);
});

it('shows Nginx listener changes as file evidence with no restore action', async () => {
  render({
    ...item,
    kind: 'nginx',
    expected: 'a'.repeat(64),
    actual: 'b'.repeat(64),
    expectedPorts: '8080',
    actualPorts: '9090',
    writable: false,
  });
  await vi.waitFor(() => expect(document.body.textContent).toContain('8080 → 9090'));
  await click('查看详情');
  await vi.waitFor(() => expect(document.body.textContent).toContain('文件中的监听端口'));
  expect(document.body.textContent).not.toContain('预演恢复');
});

it('opens an enrolled resource directly from its topology node', async () => {
  const { changes } = render({ ...item, focus: item.id }, false, item.id);
  await click('查看资源拓扑');
  expect(navigate).toHaveBeenCalledWith({
    to: '/infrastructure',
    search: { tab: 'topology', resource: item.id },
  });
  expect(changes).toEqual([]);
});
