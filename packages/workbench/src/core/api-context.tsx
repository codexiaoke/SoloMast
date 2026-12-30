import { createApiClient, type SoloMastApiClient } from '@solomast/api-client';
import { createContext, type ReactNode, useContext, useMemo } from 'react';

interface ApiContextValue {
  client: SoloMastApiClient;
  baseUrl: string;
}

const ApiClientContext = createContext<ApiContextValue | null>(null);

export interface ApiClientProviderProps {
  client: SoloMastApiClient;
  baseUrl: string;
  children: ReactNode;
}

/** Provides the generated Hey API client instance and base URL to workbench hooks. */
export function ApiClientProvider({ client, baseUrl, children }: ApiClientProviderProps) {
  const value = useMemo<ApiContextValue>(() => ({ client, baseUrl }), [client, baseUrl]);
  return <ApiClientContext.Provider value={value}>{children}</ApiClientContext.Provider>;
}

/** Creates a typed SoloMast API client bound to the configured panel origin. */
export function makeWorkbenchApiClient(baseUrl: string): SoloMastApiClient {
  return createApiClient(baseUrl);
}

/** Returns the active Hey API client; throws if called outside WorkbenchApp. */
export function useApiClient(): SoloMastApiClient {
  const ctx = useContext(ApiClientContext);
  if (!ctx) {
    throw new Error('useApiClient must be used inside WorkbenchApp.');
  }
  return ctx.client;
}

/** Returns the configured panel base URL for non-REST endpoints such as SSE streams. */
export function useApiBaseUrl(): string {
  const ctx = useContext(ApiClientContext);
  if (!ctx) {
    throw new Error('useApiBaseUrl must be used inside WorkbenchApp.');
  }
  return ctx.baseUrl;
}
