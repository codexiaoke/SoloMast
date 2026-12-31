import { createApiClient } from '@solomast/api-client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { createMemoryHistory, createRouter, RouterProvider } from '@tanstack/react-router';
import { renderToReadableStream } from 'react-dom/server';
import { expect, it, vi } from 'vitest';
import { ApiClientProvider } from '../core/api-context';
import { rootRoute } from '../routes/__root';
import { publicDownloadsRoute } from '../routes/public-downloads';
import { publicFeedbackRoute } from '../routes/public-feedback';

it.each(['/public/feedback/demo', '/public/downloads/demo'])(
  'renders %s without loading the private console or discovering a session',
  async (path) => {
    const baseUrl = 'https://panel.example';
    const client = createApiClient(baseUrl);
    const cache = new QueryClient();
    const ConsoleLayout = vi.fn(() => null);
    const router = createRouter({
      routeTree: rootRoute.addChildren([publicDownloadsRoute, publicFeedbackRoute]),
      history: createMemoryHistory({ initialEntries: [path] }),
      context: { ConsoleLayout, registerUnauthorizedHandler: vi.fn() },
    });
    await router.load();
    const stream = await renderToReadableStream(
      <QueryClientProvider client={cache}>
        <ApiClientProvider client={client} baseUrl={baseUrl}>
          <RouterProvider router={router} />
        </ApiClientProvider>
      </QueryClientProvider>,
    );
    await stream.allReady;
    const markup = await new Response(stream).text();
    expect(ConsoleLayout).not.toHaveBeenCalled();
    expect(markup).not.toBe('');
  },
);
