import { toApiClientError } from './errors';
import { type Client, createClient, createConfig } from './generated/client';
import type { ClientOptions } from './generated/types.gen';

/** Configured SoloMast HTTP client instance bound to a panel base URL. */
export type SoloMastApiClient = Client;

/**
 * Creates a strictly typed SoloMast API client configured with cookie credentials,
 * unwrapped data responses, and unified ApiClientError normalization.
 */
export function createApiClient(baseUrl = ''): SoloMastApiClient {
  const client = createClient(
    createConfig<ClientOptions>({
      baseUrl,
      credentials: 'include',
      responseStyle: 'data',
      throwOnError: true,
    }),
  );

  client.interceptors.error.use((rawError, response) => {
    // Preserve native AbortError so TanStack Query treats cancelled fetches as cancellations, not failures.
    if (rawError instanceof DOMException && rawError.name === 'AbortError') {
      return rawError;
    }
    return toApiClientError(rawError, response);
  });

  return client;
}
