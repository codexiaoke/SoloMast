import { type CreateSecretRequest, createSecret, deleteSecret } from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import {
  type LayeredConfigRecord,
  readPlatformV1Dataset,
  type ServiceConnectionRecord,
  updatePlatformV1Dataset,
} from '../../../core/platform-store';
import { settingsKeys } from './query-keys';
import { secretsListQueryOptions } from './settings.queries';

export interface SettingsHubPreviewPayload {
  connections: ServiceConnectionRecord[];
  configs: LayeredConfigRecord[];
}

/** Fetches workspace-scoped preview datasets for M5 service connections and layered configs. */
export function useSettingsHub(workspaceId: string) {
  return useQuery<SettingsHubPreviewPayload>({
    queryKey: settingsKeys.hub(workspaceId),
    enabled: Boolean(workspaceId),
    queryFn: async () => {
      const data = readPlatformV1Dataset();
      return {
        connections: data.connections,
        configs: data.layeredConfigs,
      };
    },
  });
}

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

/** Toggles a preview external service connection status (M5 placeholder). */
export function useToggleServiceConnection(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (connectionId: string) => {
      updatePlatformV1Dataset((draft) => {
        const conn = draft.connections.find((c) => c.id === connectionId);
        if (!conn) return;
        conn.status = conn.status === 'disabled' ? 'healthy' : 'disabled';
        conn.lastCallAt = '刚刚检测';
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: settingsKeys.hub(workspaceId) });
    },
  });
}
