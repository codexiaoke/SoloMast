// @vitest-environment jsdom
import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';
import { ApiClientProvider } from '../../../../core/api-context';
import { Files } from './files';

vi.mock('../../../../core/workspace-context', () => ({
  useWorkspace: () => ({ workspace: { id: 'workspace' } }),
}));

it('copies the device path but sends relative directory requests', async () => {
  const grant = '/home/test/.config/solomast/device-files';
  const client = createApiClient('https://panel.example');
  const requests: string[] = [];
  client.setConfig({
    fetch: async (input, init) => {
      const { target } = await new Request(input, init).json();
      requests.push(target);
      const item = target ? { name: 'log.txt', value: 'file' } : { name: 'demo', value: 'dir' };
      return Response.json({
        rows: [{ ...item, allowed: true, detail: '12', extra: '' }],
        content: '',
        revision: '',
      });
    },
  });
  const node = document.createElement('div');
  document.body.append(node);
  const view = createRoot(node);
  const cache = new QueryClient();
  const writeText = vi.fn().mockResolvedValue(undefined);
  const original = Object.getOwnPropertyDescriptor(navigator, 'clipboard');
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });
  try {
    view.render(
      <ApiClientProvider client={client} baseUrl="https://panel.example">
        <QueryClientProvider client={cache}>
          <Files id="edge" base="" root={grant} />
        </QueryClientProvider>
      </ApiClientProvider>,
    );
    const button = (title: string) =>
      node.querySelector<HTMLButtonElement>(`button[title="${title}"]`);
    await vi.waitFor(() => expect(button('demo')).not.toBeNull());
    expect(node.textContent).toContain(grant);
    button('demo')?.click();
    await vi.waitFor(() => expect(button('log.txt')).not.toBeNull());
    expect(button(`${grant}/demo`)).not.toBeNull();
    button('log.txt')?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true }));
    const copy = () =>
      Array.from(node.querySelectorAll('button')).find((b) => b.textContent === '复制路径');
    await vi.waitFor(() => expect(copy()).toBeDefined());
    copy()?.click();
    await vi.waitFor(() => expect(writeText).toHaveBeenCalledWith(`${grant}/demo/log.txt`));
    expect(new Set(requests)).toEqual(new Set(['', 'demo']));
  } finally {
    if (original) Object.defineProperty(navigator, 'clipboard', original);
    else Reflect.deleteProperty(navigator, 'clipboard');
    view.unmount();
    cache.clear();
    node.remove();
  }
});
