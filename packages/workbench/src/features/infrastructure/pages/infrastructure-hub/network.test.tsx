// @vitest-environment jsdom
import type { DesktopBridge } from '@solomast/desktop-bridge';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createRoot } from 'react-dom/client';
import { afterEach, expect, it, vi } from 'vitest';
import { DesktopBridgeProvider } from '../../../../core/desktop-context';
import { InfrastructureHubPage } from './index';

vi.mock('../../../../core/workspace-context', () => ({
  useWorkspace: () => ({ workspace: { id: 'w' } }),
}));
vi.mock('@tanstack/react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@tanstack/react-router')>()),
  useNavigate: () => vi.fn(),
}));

let cleanup: () => void;
afterEach(() => cleanup());

function render(desktop: DesktopBridge | null) {
  const client = new QueryClient();
  const parent = document.createElement('div');
  document.body.appendChild(parent);
  const root = createRoot(parent);
  cleanup = () => {
    root.unmount();
    client.clear();
    parent.remove();
  };
  root.render(
    <QueryClientProvider client={client}>
      <DesktopBridgeProvider value={desktop}>
        <InfrastructureHubPage initialTab="frp" />
      </DesktopBridgeProvider>
    </QueryClientProvider>,
  );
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
  await vi.waitFor(() => expect(document.body.textContent).toContain('请在桌面端管理本机连接'));
  expect(document.querySelector('button')).toBeNull();
});

it('defaults to local registration, publishes explicitly and controls only the selected network', async () => {
  const profiles = [
    { id: 'first', label: '家庭网', state: 'listening' },
    { id: 'second', label: '工作网', state: 'disconnected' },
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
  await click('断开 家庭网');
  await vi.waitFor(() =>
    expect(daemon.stopLocalShare.mock.calls).toEqual([[{ shareId: 'first' }]]),
  );
});
