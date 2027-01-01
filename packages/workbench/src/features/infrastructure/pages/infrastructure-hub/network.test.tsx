// @vitest-environment jsdom
import { createApiClient, type NetworkChange } from '@solomast/api-client';
import type { DesktopBridge } from '@solomast/desktop-bridge';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createRoot } from 'react-dom/client';
import { afterEach, expect, it, vi } from 'vitest';
import { ApiClientProvider } from '../../../../core/api-context';
import { DesktopBridgeProvider } from '../../../../core/desktop-context';
import { InfrastructureHubPage } from './index';

vi.mock('../../../../core/workspace-context', () => ({
  useWorkspace: () => ({ workspace: { id: 'wks_01mb6b8s1gfm2bnhrx0f4r0t0b' } }),
}));
vi.mock('@tanstack/react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@tanstack/react-router')>()),
  useNavigate: () => vi.fn(),
}));

let cleanup: () => void;
afterEach(() => cleanup());

const memberId = 'vnm_01mb6b8s1gfm2bnhrx0f4r0t0c';
const workspaceId = 'wks_01mb6b8s1gfm2bnhrx0f4r0t0b';
const netId = 'vnet_01mb6b8s1gfm2bnhrx0f4r0t0d';
const cidr = '10.89.21.0/24';
const destination = '10.89.21.2:8080';
const expiresAt = new Date(Date.now() + 600000).toISOString();
function render(desktop: DesktopBridge | null, owner = true) {
  const api = createApiClient('https://panel.example');
  const commands: NetworkChange[] = [];
  const members: unknown[] = [];
  const networks: unknown[] = [];
  const relay = {
    id: 'east',
    node: 'edge',
    deviceId: 'dev_approved',
    budget: {
      version: 3,
      mbps: 10,
      quotaMiB: 1024,
      period: 'month',
      usedBytes: 4096,
      heldBytes: 1024,
      slotBytes: 2048,
      applied: true,
      exhausted: false,
      sampledAt: '2026-12-31T10:00:00Z',
    },
    peer: 'tcp://east.example:10001',
    binding: 'approved',
    version: 0,
    enabled: false,
    state: 'stopped',
  };
  api.setConfig({
    fetch: async (input, init) => {
      const req = new Request(input, init);
      expect(req.url).toContain(`/workspaces/${workspaceId}/virtual-networks`);
      if (!owner)
        return Response.json(
          { code: 'DEVICE_OWNER_REQUIRED', message: 'Forbidden' },
          { status: 403 },
        );
      if (req.method === 'POST') {
        const op = await req.json();
        commands.push(op);
        if (op.action === 'create')
          networks.push({
            name: op.name,
            id: netId,
            cidr,
            configured: true,
            destination,
            relays: [relay],
          });
        if (op.action === 'enableRelay' || op.action === 'disableRelay') {
          relay.enabled = op.action === 'enableRelay';
          relay.state = relay.enabled ? 'listening' : 'pending';
          relay.version++;
        }
        if (op.action === 'invite')
          members.push({
            networkId: netId,
            id: memberId,
            deviceName: op.name,
            state: 'pending',
            address: '10.89.21.3',
            inviteUntil: expiresAt,
            validUntil: expiresAt,
          });
        if (op.action === 'revoke') members.length = 0;
        return Response.json({ id: op.action === 'invite' ? memberId : netId });
      }
      return Response.json({ networks, members, availableCidrs: [cidr] });
    },
  });
  const dialog = HTMLDialogElement.prototype;
  const { showModal, close } = dialog;
  dialog.showModal = function () {
    this.open = true;
  };
  dialog.close = function () {
    this.open = false;
  };
  const client = new QueryClient();
  const parent = document.createElement('div');
  document.body.appendChild(parent);
  const root = createRoot(parent);
  cleanup = () => {
    root.unmount();
    client.clear();
    parent.remove();
    Object.assign(dialog, { showModal, close });
  };
  root.render(
    <ApiClientProvider client={api} baseUrl="https://panel.example">
      <QueryClientProvider client={client}>
        <DesktopBridgeProvider value={desktop}>
          <InfrastructureHubPage initialTab="frp" />
        </DesktopBridgeProvider>
      </QueryClientProvider>
    </ApiClientProvider>,
  );
  return commands;
}

function button(text: string) {
  const el = Array.from(document.querySelectorAll('button')).find(
    (el) => el.textContent?.trim() === text || el.getAttribute('aria-label') === text,
  );
  if (!el) throw new Error(`Missing button ${text}`);
  return el;
}

async function click(text: string) {
  await vi.waitFor(() => expect(button(text).disabled).toBe(false));
  button(text).click();
}

it('keeps the web route free of desktop controls', async () => {
  render(null);
  await vi.waitFor(() => expect(button('创建网络')).toBeDefined());
  expect(document.body.textContent).not.toContain('生成本机申请码');
  expect(document.body.textContent).not.toContain('登记本机预览');
});

it('defaults to local registration, publishes explicitly and controls only the selected network', async () => {
  const profiles = [
    {
      id: 'first',
      label: '家庭网',
      state: 'listening',
      path: {
        state: 'relay',
        relay: 'east',
        hops: 2,
        nextHopMs: 0.32,
        quality: { reason: 'cooldown', switches: 1, onward: false },
        sampledAt: expiresAt,
        changedAt: expiresAt,
      },
    },
    {
      id: 'second',
      label: '工作网',
      state: 'disconnected',
      allowTun: true,
      stun: '192.0.2.1:3478, 192.0.2.2:3478',
    },
    { id: 'third', label: '测试网', state: 'expired' },
  ];
  const daemon = {
    getStatus: vi.fn(async () => ({
      connected: true,
      hostRole: 'dev_channel',
      shares: [
        {
          kind: 'preview',
          id: 'old',
          label: 'Legacy',
          publicUrl: 'https://unverified.test',
          localTarget: '127.0.0.1:3000',
        },
      ],
    })),
    listNetworks: vi.fn(async () =>
      profiles.map((p) => ({
        ...p,
        virtualAddress: '10.11.12.13/24',
        localTarget: '127.0.0.1:3001',
        destination: '10.11.12.14:80',
        expiresAt: '2030-01-01T00:00:00Z',
      })),
    ),
    createLocalPreview: vi.fn(async () => ({})),
    checkTunnel: vi.fn(async () => 'routeConflict'),
    connectNetwork: vi.fn(async () => ({ localTarget: '127.0.0.1:3001' })),
    stopLocalShare: vi.fn(async () => ({ stopped: true })),
  };
  render({ daemon, events: { onDaemonStatusChanged: () => () => {} } } as unknown as DesktopBridge);
  await vi.waitFor(() => expect(button('连接 测试网').disabled).toBe(true));
  expect(document.body.textContent).toContain('本机已监听');
  expect(document.body.textContent).not.toContain('https://unverified.test');
  await click('登记本机预览');
  await vi.waitFor(() =>
    expect(daemon.createLocalPreview).toHaveBeenCalledWith({
      port: 5173,
      publish: false,
      ttlMinutes: 120,
    }),
  );
  await click('发布到公网');
  await click('发布 HTTPS 预览');
  await vi.waitFor(() =>
    expect(daemon.createLocalPreview).toHaveBeenCalledWith({
      port: 5173,
      publish: true,
      ttlMinutes: 1440,
    }),
  );
  await click('连接 工作网');
  await vi.waitFor(() =>
    expect(daemon.connectNetwork).toHaveBeenCalledWith({ instanceId: 'second' }),
  );
  expect(document.body.textContent).toContain('经中继 · east');
  expect(document.body.textContent).toContain('下一跳 0.32 ms');
  expect(document.body.textContent).toContain('切换冷却中，当前中继故障时仍可换路');
  expect(document.body.textContent).toContain('本次连接因延迟切换 1 次');
  expect(document.body.textContent).toContain('仅比较本机到中继的往返时间');
  document.querySelector<HTMLInputElement>('input[aria-label="为 工作网 启用 UDP 打洞"]')?.click();
  document.querySelector<HTMLInputElement>('input[aria-label="查看 工作网 的连接路径"]')?.click();
  await vi.waitFor(() => expect(document.body.textContent).toContain('仅在受信单用户电脑上使用'));
  await click('连接 工作网');
  await vi.waitFor(() =>
    expect(daemon.connectNetwork).toHaveBeenLastCalledWith({
      instanceId: 'second',
      observe: true,
      p2p: true,
    }),
  );
  document.querySelector<HTMLInputElement>('input[aria-label="使用 工作网 的虚拟网卡"]')?.click();
  await vi.waitFor(() => expect(document.body.textContent).toContain('本次连接不转发单个端口'));
  expect(daemon.checkTunnel).not.toHaveBeenCalled();
  await click('检查网卡环境');
  await vi.waitFor(() => expect(document.body.textContent).toContain('请核对 VPN 路由'));
  expect(daemon.checkTunnel).toHaveBeenCalledWith({ instanceId: 'second', p2p: false });
  expect(daemon.connectNetwork).toHaveBeenCalledTimes(2);
  document.querySelector<HTMLInputElement>('input[aria-label="为 工作网 启用 UDP 打洞"]')?.click();
  await vi.waitFor(() => expect(document.body.textContent).not.toContain('请核对 VPN 路由'));
  daemon.checkTunnel.mockResolvedValueOnce('ready');
  await click('检查网卡环境');
  await vi.waitFor(() => expect(document.body.textContent).toContain('本机检查通过'));
  expect(daemon.checkTunnel).toHaveBeenLastCalledWith({ instanceId: 'second', p2p: true });
  expect(daemon.connectNetwork).toHaveBeenCalledTimes(2);
  document.querySelector<HTMLInputElement>('input[aria-label="为 工作网 启用 UDP 打洞"]')?.click();
  await vi.waitFor(() => expect(document.body.textContent).not.toContain('本机检查通过'));
  await click('连接 工作网');
  await vi.waitFor(() =>
    expect(daemon.connectNetwork).toHaveBeenLastCalledWith({ instanceId: 'second', tun: true }),
  );
  await click('断开 家庭网');
  await vi.waitFor(() =>
    expect(daemon.stopLocalShare.mock.calls).toEqual([[{ shareId: 'first' }]]),
  );
});

function fill(label: string, value: string) {
  const el = document.querySelector(`input[aria-label="${label}"]`);
  if (!el) throw Error(`Missing ${label}`);
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(el, value);
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

it('hides workspace administration when access is denied', async () => {
  render(null, false);
  await vi.waitFor(() =>
    expect(document.body.textContent).toContain('仅工作空间所有者兼面板超级管理员'),
  );
  expect(document.body.textContent).not.toContain('创建网络');
});

it('approves this device, rechecks a changed port and installs without connecting', async () => {
  const code = 'a'.repeat(64);
  const daemon = {
    getStatus: async () => ({ connected: true, hostRole: 'dev_channel', shares: [] }),
    listNetworks: async () => [
      {
        id: 'saved',
        label: '开发网',
        state: 'disconnected',
        localTarget: '127.0.0.1:18080',
        expiresAt,
      },
      { id: 'old', label: '旧网', state: 'expired', localTarget: '127.0.0.1:18081', expiresAt },
    ],
    requestNetwork: async () => ({ code, expiresAt }),
    inspectNetwork: vi.fn(async ({ port }: { port: number }) => ({
      relayCount: 2,
      label: '家庭网',
      virtualAddress: '10.89.21.3/24',
      localTarget: `127.0.0.1:${port}`,
      destination,
      expiresAt,
    })),
    joinNetwork: vi.fn(async () => ({ confirmed: true })),
    connectNetwork: vi.fn(),
  };
  const commands = render({
    daemon,
    events: { onDaemonStatusChanged: () => () => {} },
  } as unknown as DesktopBridge);
  await click('创建网络');
  await vi.waitFor(() => fill('网络名称', '家庭网'));
  await click('保存网络');
  await click('生成本机申请码');
  await click('邀请设备');
  await click('使用本机申请码');
  fill('设备备注', '工作笔记本');
  await click('批准申请');
  await click('核对邀请');
  const invitation = `${workspaceId}.${memberId}`;
  await vi.waitFor(() => expect(button('确认加入')).toBeDefined());
  expect(commands).toEqual([
    { action: 'create', name: '家庭网', cidr },
    { action: 'invite', name: '工作笔记本', networkId: netId, requestCode: code, hours: 24 },
  ]);
  expect(document.body.textContent).toContain('2 个备用中继');
  expect(daemon.inspectNetwork).toHaveBeenCalledWith({ invitation, port: 18081 });
  expect(document.body.textContent).toContain(`127.0.0.1:18081 → ${destination}`);
  fill('本机端口', '18080');
  await vi.waitFor(() => expect(document.body.textContent).toContain('已有网络使用这个端口'));
  fill('本机端口', '18888');
  await vi.waitFor(() => expect(document.body.textContent).not.toContain('确认加入'));
  await click('核对邀请');
  await click('确认加入');
  await vi.waitFor(() =>
    expect(daemon.joinNetwork).toHaveBeenCalledWith({ invitation, port: 18888 }),
  );
  expect(daemon.connectNetwork).not.toHaveBeenCalled();
  await click('撤销授权');
  await click('确认撤销授权');
  await vi.waitFor(() => expect(commands.at(-1)).toEqual({ action: 'revoke', memberId }));
});

it('installs only the reviewed node service without enabling a relay', async () => {
  const commands = render(null);
  await click('创建网络');
  await vi.waitFor(() => fill('网络名称', '开发网'));
  await click('保存网络');
  await click('安装节点服务 edge');
  await vi.waitFor(() => expect(document.body.textContent).toContain('dev_approved'));
  await click('确认安装节点服务');
  await vi.waitFor(() =>
    expect(commands.slice(1)).toEqual([
      {
        action: 'installRelay',
        networkId: netId,
        relayId: 'east',
        binding: 'approved',
        version: 0,
      },
    ]),
  );
});

it('confirms relay changes with the reviewed version and waits for the stop receipt', async () => {
  const commands = render(null);
  await click('创建网络');
  await vi.waitFor(() => fill('网络名称', '开发网'));
  await click('保存网络');
  await click('部署中继 east');
  await vi.waitFor(() => expect(document.body.textContent).toContain('节点 edge 将部署'));
  await click('确认启用中继');
  await click('停用中继 east');
  await vi.waitFor(() =>
    expect(document.body.textContent).toContain('目前没有其他已确认监听的中继'),
  );
  await click('确认停用中继');
  await vi.waitFor(() => expect(document.body.textContent).toContain('等待停止回执'));
  expect(document.body.textContent).not.toContain('移除网络');
  expect(commands.slice(1)).toEqual(
    ['enableRelay', 'disableRelay'].map((action, version) => ({
      action,
      version,
      networkId: netId,
      relayId: 'east',
      binding: 'approved',
    })),
  );
});

it('reviews and edits a shared node policy using the node revision', async () => {
  const commands = render(null);
  await click('创建网络');
  await vi.waitFor(() => fill('网络名称', '工作网'));
  await click('保存网络');
  await click('设置节点 edge 的限额');
  await vi.waitFor(() => expect(document.body.textContent).toContain('节点已用 4.0 KiB'));
  expect(document.body.textContent).toContain('待核实 1.0 KiB');
  fill('总带宽（Mbps）', '12');
  fill('周期流量（MiB）', '2048');
  await click('保存节点限额');
  await vi.waitFor(() =>
    expect(commands.at(-1)).toEqual({
      action: 'setRelayLimits',
      networkId: netId,
      relayId: 'east',
      binding: 'approved',
      version: 3,
      policy: { mbps: 12, quotaMiB: 2048, period: 'month' },
    }),
  );
});
