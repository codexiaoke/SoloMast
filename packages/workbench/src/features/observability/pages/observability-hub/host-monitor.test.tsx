// @vitest-environment jsdom
import { createApiClient, type DeviceMetricValues } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';
import { ApiClientProvider } from '../../../../core/api-context';
import { useRefreshModeStore } from '../../../../shared/hooks/use-refresh-mode';
import { ObservabilityHubPage } from './index';

const navigate = vi.hoisted(() => vi.fn());
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => navigate }));
vi.mock('../../../../core/workspace-context', () => ({
  useWorkspace: () => ({ workspace: { id: 'ws' } }),
}));

function click(label: string) {
  const button = Array.from(document.querySelectorAll('button')).find(
    (el) => el.getAttribute('aria-label') === label || el.textContent?.trim() === label,
  );
  if (!button) throw Error(`No button: ${label}`);
  button.click();
}

it('loads only the selected host, handles missing capabilities and stops showing revoked history', async () => {
  const node = document.createElement('div');
  document.body.append(node);
  const root = createRoot(node);
  const cache = new QueryClient();
  const client = createApiClient('https://panel.example');
  const urls: string[] = [];
  let revoked = false;
  const one = {
    id: 'dev_a',
    host: 'alpha',
    online: true,
    addresses: [],
    lastSeen: '2026-12-31T00:00:00Z',
    uptime: 120,
    cpu: 28,
    cores: 2,
    memory: 1024,
    available: 256,
    disk: 4096,
    free: 1024,
    tx: 20,
    rx: 30,
  };
  const two = { ...one, id: 'dev_b', host: 'beta', online: false };
  const average: DeviceMetricValues = { cpu: 34, memory: 75, rx: 1, tx: 5, disk: 44 };
  client.setConfig({
    fetch: async (input, init) => {
      const path = new Request(input, init).url.split('/workspaces/ws/devices')[1] ?? '';
      urls.push(path);
      if (!path) return Response.json({ items: revoked ? [one] : [one, two] });
      return Response.json({
        start: 100,
        end: 1000,
        stepSeconds: 15,
        points: [
          {
            at: 290,
            gap: true,
            samples: 2,
            average,
            minimum: { ...average, cpu: 8 },
            maximum: { ...average, cpu: 60 },
          },
        ],
      });
    },
  });
  function render(host?: string) {
    root.render(
      <ApiClientProvider baseUrl="https://panel.example" client={client}>
        <QueryClientProvider client={cache}>
          <ObservabilityHubPage initialTab="metrics" host={host} window="1h" />
        </QueryClientProvider>
      </ApiClientProvider>,
    );
  }
  useRefreshModeStore.getState().setMode('manual');
  try {
    render('dev_b');
    await vi.waitFor(() => expect(node.textContent).toContain('峰值 60%'));
    expect(urls).toEqual(['', '/dev_b/metrics?window=1h']);
    expect(node.textContent).toContain('主机已离线');
    expect(node.textContent).toContain('采样有中断');
    expect(node.textContent).toContain('未收到磁盘读写数据');
    expect(node.textContent).not.toContain('查看进程');
    click('7 天');
    expect(navigate).toHaveBeenCalledWith(
      expect.objectContaining({ search: { tab: 'metrics', host: 'dev_b', window: '7d' } }),
    );
    click('监控主机');
    await vi.waitFor(() => expect(document.querySelector('[role="option"]')).toBeTruthy());
    document.querySelector<HTMLButtonElement>('[role="option"]')?.click();
    expect(navigate).toHaveBeenCalledWith(
      expect.objectContaining({ search: { tab: 'metrics', host: 'dev_a', window: '1h' } }),
    );
    render('dev_a');
    await vi.waitFor(() => expect(urls).toContain('/dev_a/metrics?window=1h'));
    click('查看进程');
    expect(navigate).toHaveBeenCalledWith({
      to: '/devices',
      search: { host: 'dev_a', tab: 'processes' },
    });
    render('dev_b');
    await vi.waitFor(() => expect(node.textContent).toContain('主机已离线'));
    revoked = true;
    await cache.invalidateQueries({ queryKey: ['ws', 'devices'] });
    await vi.waitFor(() => expect(node.textContent).toContain('找不到此主机'));
    expect(node.textContent).not.toContain('峰值');
  } finally {
    root.unmount();
    node.remove();
    cache.clear();
    useRefreshModeStore.getState().setMode('standard');
  }
});
