import createClient from 'openapi-fetch';

import type { components, paths } from './generated/openapi';

export type ApiErrorResponse = components['schemas']['ErrorResponse'];
export type HealthResponse = components['schemas']['HealthResponse'];

/**
 * Creates a strictly typed SoloMast OpenAPI client bound to the given panel base URL.
 */
export function createApiClient(baseUrl = '') {
  return createClient<paths>({
    baseUrl,
    credentials: 'include',
  });
}

export type SoloMastApiClient = ReturnType<typeof createApiClient>;
