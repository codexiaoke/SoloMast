import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createMemoryHistory, createRouter, Outlet, RouterProvider } from '@tanstack/react-router';
import { createRoot } from 'react-dom/client';
import { afterEach, expect, vi } from 'vitest';
import { ApiClientProvider } from '../../core/api-context';
import { rootRoute } from '../../routes/__root';
import { infrastructureRoute } from '../../routes/infrastructure';
import { publicRepoRoute } from '../../routes/public-repo';
import { repoDetailRoute } from '../../routes/repo-detail';
import { reposRoute } from '../../routes/repos';
import { reposImportsRoute } from '../../routes/repos-imports';
import { reposPullsRoute } from '../../routes/repos-pulls';

const session = vi.hoisted(() => ({ role: 'member' }));
vi.mock('../../core/workspace-context', () => ({
  WorkspaceProvider: ({ children }: { children: React.ReactNode }) => children,
  useWorkspace: () => ({
    workspace: { id: 'w' },
    user: { id: 'usr_hidden', role: session.role },
    workspaces: [{ id: 'w', name: 'team' }],
  }),
}));

export const repo = {
  id: 'r',
  workspaceId: 'w',
  state: 'ready',
  name: 'demo',
  visibility: 'private',
  defaultBranch: 'main',
  description: '',
  homepage: '',
  topics: [] as string[],
  starCount: 0,
  starred: false,
  forkCount: 0,
  allowPrivateFork: false,
};
export const headOid = 'a'.repeat(40),
  baseOid = 'b'.repeat(40);
export const pull = {
  number: 3,
  title: '修复测试',
  state: 'open',
  headOid,
  baseOid,
  sourceBranch: 'fix',
  targetBranch: 'main',
  description: '**请求正文**',
  currentRevision: { headOid, baseOid },
  reviewSummary: { approved: 1 },
  checks: [],
  unresolvedThreads: 0,
  updatedAt: '2026-01-01',
};
export const gate = {
  headOid,
  baseOid,
  mergeable: true,
  conflictFiles: [],
  policyDecision: { allowed: true, violations: [] },
};
export const diff = {
  headOid,
  baseOid,
  files: [{ path: 'a.ts', additions: 1, deletions: 1 }],
  patch: 'diff --git a/a.ts b/a.ts\n@@ -4 +4 @@\n-old\n+new\n',
};
const api = '/api/v1/workspaces/w/repositories/r';
const cleanups: Array<() => void> = [];
afterEach(() => {
  for (const fn of cleanups.splice(0)) fn();
});
export function element<T extends HTMLElement = HTMLElement>(selector: string) {
  const node = document.querySelector<T>(selector);
  if (!node) throw new Error(`Missing ${selector}: ${document.body.textContent}`);
  return node;
}
export function button(label: string) {
  const b = Array.from(document.querySelectorAll<HTMLButtonElement>('button')).findLast(
    (b) =>
      b.textContent?.trim() === label ||
      (b.getAttribute('role') === 'tab' && b.firstElementChild?.textContent?.trim() === label),
  );
  if (!b) throw new Error(`Missing ${label}: ${document.body.textContent}`);
  return b;
}
export async function click(label: string) {
  const control = await vi.waitFor(() => {
    const node = button(label);
    expect(node.disabled).toBe(false);
    return node;
  });
  control.click();
}
export function enter(label: string, value: string) {
  const field = element<HTMLInputElement | HTMLTextAreaElement>(`[aria-label="${label}"]`);
  const proto =
    field instanceof HTMLInputElement ? HTMLInputElement.prototype : HTMLTextAreaElement.prototype;
  Object.getOwnPropertyDescriptor(proto, 'value')?.set?.call(field, value);
  field.dispatchEvent(new Event('input', { bubbles: true }));
}
export async function visible(value: string) {
  await vi.waitFor(() => expect(document.body.textContent).toContain(value));
}
export async function mount(url: string, responses: Record<string, unknown> = {}, role = 'member') {
  session.role = role;
  const calls: Request[] = [];
  const baseUrl = 'https://panel.example';
  const client = createApiClient(baseUrl);
  const guest = url.startsWith('/public/');
  const prefix = guest ? '/api/v1/public/repositories/w/demo' : api;
  const fixtures: Record<string, unknown> = {
    'GET ': guest ? { ...repo, archived: false } : repo,
    'GET /insights': {
      commitOid: headOid,
      commitCount: 1,
      commitCountCapped: false,
      languages: [],
      contributors: [],
      contributorCount: 0,
      community: {},
    },
    'GET /pull-requests/3': pull,
    'GET /pull-requests/3/mergeability': gate,
    'GET /pull-requests/3/diff': diff,
    ...responses,
  };
  client.setConfig({
    fetch: async (input, init) => {
      const request = new Request(input, init);
      calls.push(request);
      const path = new URL(request.url).pathname;
      const result =
        fixtures[`${request.method} ${path.startsWith(prefix) ? path.slice(prefix.length) : path}`];
      if (typeof result === 'function') return Response.json(result());
      if (result instanceof Response) return result.clone();
      return Response.json(result ?? { items: [] });
    },
  });
  const cache = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: 30000 } },
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      repoDetailRoute,
      publicRepoRoute,
      reposRoute,
      reposPullsRoute,
      reposImportsRoute,
      infrastructureRoute,
    ]),
    history: createMemoryHistory({ initialEntries: [url] }),
    context: { ConsoleLayout: Outlet, registerUnauthorizedHandler: vi.fn() },
  });
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  window.scrollTo = vi.fn();
  await router.load();
  const target = document.createElement('div');
  document.body.append(target);
  const root = createRoot(target);
  cleanups.push(() => {
    root.unmount();
    cache.clear();
    target.remove();
  });
  root.render(
    <ApiClientProvider baseUrl={baseUrl} client={client}>
      <QueryClientProvider client={cache}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </ApiClientProvider>,
  );
  async function write(path: string, method = 'POST') {
    const req = await vi.waitFor(() => {
      const found = calls.find(
        (r) =>
          r.method === method &&
          new URL(r.url).pathname === (path.startsWith('/api/') ? path : prefix + path),
      );
      if (!found) throw new Error(`Missing ${method} ${path}: ${document.body.textContent}`);
      return found;
    });
    return req.body ? req.clone().json() : null;
  }
  return { calls, write, router, cache };
}

export const binary = new Uint8Array([0, 255, 128]);
export function capture() {
  const save = vi.fn<(blob: Blob) => string>(() => 'blob:demo');
  const names: string[] = [];
  Object.defineProperty(URL, 'createObjectURL', { value: save, configurable: true });
  Object.defineProperty(URL, 'revokeObjectURL', { value: vi.fn(), configurable: true });
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    names.push(this.download);
  });
  return async (name: string) => {
    await vi.waitFor(() => expect(names).toEqual([name]));
    expect(
      new Uint8Array((await save.mock.calls[0]?.[0].arrayBuffer()) ?? new ArrayBuffer(0)),
    ).toEqual(binary);
  };
}
