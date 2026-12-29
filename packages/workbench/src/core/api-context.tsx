import { createApiClient, type SoloMastApiClient } from '@solomast/api-client';
import { createContext, useContext } from 'react';

const ApiClientContext = createContext<SoloMastApiClient | null>(null);

/** Provides the generated OpenAPI client instance to workbench feature hooks. */
export const ApiClientProvider = ApiClientContext.Provider;

/** Creates a typed SoloMast API client bound to the configured panel origin. */
export function makeWorkbenchApiClient(baseUrl: string): SoloMastApiClient {
  return createApiClient(baseUrl);
}

/** Returns the active OpenAPI client; throws if called outside WorkbenchApp. */
export function useApiClient(): SoloMastApiClient {
  const client = useContext(ApiClientContext);
  if (!client) {
    throw new Error('useApiClient must be used inside WorkbenchApp.');
  }
  return client;
}
