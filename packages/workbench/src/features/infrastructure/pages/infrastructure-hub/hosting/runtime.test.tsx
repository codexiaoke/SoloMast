// @vitest-environment jsdom
import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';
import { ApiClientProvider } from '../../../../../core/api-context';
import { languages } from './hosting';
import { Runtimes } from './runtime';
import { runtimeDefaults } from './runtime-editor';

vi.mock('../../../../../core/workspace-context', () => ({
  useWorkspace: () => ({ workspace: { id: 'workspace' } }),
}));
it('offers a start command and a default tag for each language', () => {
  expect(Object.keys(languages)).toHaveLength(6);
  for (const lang of Object.keys(languages)) {
    const v = runtimeDefaults(lang);
    expect(v.version).toBeTruthy();
    if (lang !== 'php') expect(v.entry).toBeTruthy();
    expect(v.port).toBeGreaterThan(1023);
  }
});
it('creates a runtime draft without dispatching an implicit server change', async () => {
  const client = createApiClient('https://panel.example');
  const calls: unknown[] = [];
  client.setConfig({
    fetch: async (input, init) => {
      const req = new Request(input, init);
      if (req.method === 'POST') {
        calls.push(await req.json());
        return Response.json({ state: 'draft', id: 'r1', text: '', history: [] });
      }
      if (req.url.endsWith('/hosting')) return Response.json({ records: [] });
      return Response.json({ sources: [], instances: [], devices: [] });
    },
  });
  const rootNode = document.createElement('div');
  document.body.append(rootNode);
  const cache = new QueryClient();
  const root = createRoot(rootNode);
  const previous = HTMLDialogElement.prototype.showModal;
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  try {
    root.render(
      <ApiClientProvider baseUrl="https://panel.example" client={client}>
        <QueryClientProvider client={cache}>
          <Runtimes />
        </QueryClientProvider>
      </ApiClientProvider>,
    );
    await vi.waitFor(() => {
      const add = document.querySelector<HTMLButtonElement>('header button');
      expect(add?.disabled).toBe(false);
      add?.click();
    });
    await vi.waitFor(() => expect(document.querySelector('form#runtime')).toBeTruthy());
    for (const [name, value] of [
      ['名称', 'Demo'],
      ['运行目录', '/srv/solomast/demo'],
    ] as const) {
      const el = document.querySelector(`input[aria-label="${name}"]`);
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(el, value);
      el?.dispatchEvent(new Event('input', { bubbles: true }));
    }
    document.querySelector<HTMLFormElement>('form#runtime')?.requestSubmit();
    await vi.waitFor(() =>
      expect(calls).toEqual([
        {
          action: 'save',
          spec: expect.objectContaining({
            name: 'Demo',
            directory: '/srv/solomast/demo',
            kind: 'runtime',
            type: 'node',
          }),
        },
      ]),
    );
  } finally {
    HTMLDialogElement.prototype.showModal = previous;
    root.unmount();
    cache.clear();
    rootNode.remove();
  }
});
