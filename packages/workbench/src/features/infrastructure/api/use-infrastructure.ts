import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  type DomainCertRecord,
  type FrpTunnelRecord,
  readPlatformV1Dataset,
  updatePlatformV1Dataset,
} from '../../../core/platform-store';
import { type DeviceNode, readWorkbenchDataset } from '../../../core/workbench-store';
import { infrastructureKeys } from './query-keys';

export interface InfrastructureHubPayload {
  devices: DeviceNode[];
  tunnels: FrpTunnelRecord[];
  domains: DomainCertRecord[];
}

/** Fetches workspace devices, frp tunnels and HTTPS domains. */
export function useInfrastructureHub(workspaceId: string) {
  return useQuery<InfrastructureHubPayload>({
    queryKey: infrastructureKeys.hub(workspaceId),
    queryFn: async () => {
      const wb = readWorkbenchDataset();
      const plat = readPlatformV1Dataset();
      return {
        devices: wb.devices,
        tunnels: plat.frpTunnels,
        domains: plat.domains,
      };
    },
  });
}

/** Updates a frp tunnel's access policy, pause state, or offline notice page setting. */
export function useUpdateFrpTunnel(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      tunnelId,
      accessPolicy,
      paused,
      offlinePageEnabled,
    }: {
      tunnelId: string;
      accessPolicy?: FrpTunnelRecord['accessPolicy'];
      paused?: boolean;
      offlinePageEnabled?: boolean;
    }) => {
      updatePlatformV1Dataset((draft) => {
        const tunnel = draft.frpTunnels.find((t) => t.id === tunnelId);
        if (!tunnel) return;
        if (accessPolicy !== undefined) tunnel.accessPolicy = accessPolicy;
        if (paused !== undefined) {
          tunnel.paused = paused;
          tunnel.status = paused ? 'paused' : 'online';
        }
        if (offlinePageEnabled !== undefined) tunnel.offlinePageEnabled = offlinePageEnabled;
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: infrastructureKeys.hub(workspaceId) });
    },
  });
}
