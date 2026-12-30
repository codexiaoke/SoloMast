import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  type LayeredConfigRecord,
  readPlatformV1Dataset,
  type SecretRefRecord,
  type ServiceConnectionRecord,
  updatePlatformV1Dataset,
} from '../../../core/platform-store';
import { settingsKeys } from './query-keys';

export interface SettingsHubPayload {
  secrets: SecretRefRecord[];
  connections: ServiceConnectionRecord[];
  configs: LayeredConfigRecord[];
}

/** Fetches workspace-scoped encrypted secret refs, external service connections, and configs. */
export function useSettingsHub(workspaceId: string) {
  return useQuery<SettingsHubPayload>({
    queryKey: settingsKeys.hub(workspaceId),
    queryFn: async () => {
      const data = readPlatformV1Dataset();
      return {
        secrets: data.secrets,
        connections: data.connections,
        configs: data.layeredConfigs,
      };
    },
  });
}

/** Rotates a secret reference timestamp while keeping secret values strictly write-only/masked. */
export function useRotateSecretRef(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (secretId: string) => {
      updatePlatformV1Dataset((draft) => {
        const secret = draft.secrets.find((s) => s.id === secretId);
        if (!secret) return;
        secret.updatedAt = '刚刚轮换';
        secret.lastUsedAt = '刚刚';
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: settingsKeys.hub(workspaceId) });
    },
  });
}

/** Toggles an external service connection status (healthy vs disabled) after impact review. */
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
