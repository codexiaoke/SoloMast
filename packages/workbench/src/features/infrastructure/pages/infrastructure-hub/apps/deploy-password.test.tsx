// @vitest-environment jsdom
import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createRoot } from 'react-dom/client';
import { expect, it, vi } from 'vitest';
import { ApiClientProvider } from '../../../../../core/api-context';
import { Password } from './deploy-password';

vi.mock('../../../../../core/workspace-context', () => ({
  useWorkspace: () => ({ workspace: { id: 'w' }, user: { id: 'owner' } }),
}));

const entry = {
  id: 'db',
  name: 'Local DB',
  kind: 'database',
  scope: 'personal',
  revision: 2,
  folder: 'Development',
  ownerId: 'owner',
  canView: true,
  revealable: true,
};
const baseUrl = 'https://panel.example';

function button(name: string) {
  const el = document.querySelector<HTMLButtonElement>(`button[aria-label="${name}"]`);
  if (!el) throw Error(`Missing button: ${name}`);
  return el;
}

it('keeps the installation form intact while unlocking and only reveals the selected usable credential', async () => {
  const client = createApiClient(baseUrl);
  const reveals: unknown[] = [];
  let unlocked = false;
  client.setConfig({
    fetch: async (input, init) => {
      const req = new Request(input, init);
      if (req.url.endsWith('/vault/session')) {
        unlocked = true;
        return Response.json({ configured: true, unlocked });
      }
      if (req.url.endsWith('/vault/reveal')) {
        reveals.push(await req.json());
        return Response.json({ fields: { password: 'sample-password' } });
      }
      return Response.json({
        session: { configured: true, unlocked },
        entries: unlocked
          ? [
              entry,
              ...[
                { disabled: true },
                { trashed: true },
                { canView: false },
                { revealable: false },
                { projectId: 'prj' },
                { ownerId: 'other' },
                { provider: 'cloud' },
                { expires: '2000-01-01' },
              ].map((extra, i) => ({ ...entry, id: String(i), name: 'Restricted', ...extra })),
            ]
          : [],
      });
    },
  });
  const target = document.createElement('div');
  document.body.append(target);
  const cache = new QueryClient();
  const root = createRoot(target);
  const fill = vi.fn();
  const original = HTMLDialogElement.prototype.showModal;
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  try {
    root.render(
      <ApiClientProvider baseUrl={baseUrl} client={client}>
        <QueryClientProvider client={cache}>
          <Password
            id="password"
            label="root 密码"
            value="previous-value"
            fill={fill}
            existing={false}
          />
        </QueryClientProvider>
      </ApiClientProvider>,
    );
    await vi.waitFor(() => button('从保险库填入'));
    const before = target.textContent;
    button('从保险库填入').click();
    await vi.waitFor(() => expect(document.querySelector('dialog[open] form')).toBeTruthy());
    expect(target.textContent).toBe(before);
    expect(fill).not.toHaveBeenCalled();
    const password = document.querySelector<HTMLInputElement>('dialog input[type=password]');
    if (!password) throw Error('Missing vault prompt');
    password.value = 'vault-test-password';
    password.form?.requestSubmit();
    await vi.waitFor(() => button('填入 Local DB'));
    expect(document.body.textContent).not.toContain('Restricted');
    expect(reveals).toEqual([]);
    button('填入 Local DB').click();
    await vi.waitFor(() => expect(fill).toHaveBeenCalledWith('sample-password'));
    expect(reveals).toEqual([{ id: 'db', revision: 2 }]);
    expect(document.querySelector('dialog')).toBeNull();
    expect(target.querySelector('input')?.type).toBe('password');
    expect(target.textContent).toContain('Local DB');
    expect(
      JSON.stringify(
        cache
          .getMutationCache()
          .getAll()
          .map((m) => m.state),
      ),
    ).not.toContain('sample-password');
  } finally {
    root.unmount();
    target.remove();
    cache.clear();
    HTMLDialogElement.prototype.showModal = original;
  }
});
