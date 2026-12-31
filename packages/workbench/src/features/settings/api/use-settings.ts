import { type CreateSecretRequest, createSecret, deleteSecret } from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import { settingsKeys } from './query-keys';
import { secretsListQueryOptions } from './settings.queries';

/** Queries real encrypted secret metadata from GET /api/v1/workspaces/{workspaceId}/secrets. */
export function useSecretsList(workspaceId: string) {
  const client = useApiClient();
  return useQuery(secretsListQueryOptions(client, workspaceId));
}

/** Persists a new write-only AES-256-GCM encrypted secret into the workspace vault. */
export function useCreateSecret(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    gcTime: 0,
    networkMode: 'always',
    mutationFn: (body: CreateSecretRequest) =>
      createSecret({
        client,
        path: { workspaceId },
        body,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: settingsKeys.secrets(workspaceId) });
      // Cross-module invalidation updates secret pickers inside AI Model Center.
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'agents'] });
    },
  });
}

/** Deletes an unreferenced encrypted secret; surfaces 409 SECRET_IN_USE when still bound. */
export function useDeleteSecret(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (secretId: string) =>
      deleteSecret({
        client,
        path: { workspaceId, secretId },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: settingsKeys.secrets(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'agents'] });
    },
  });
}
