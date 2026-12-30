import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import {
  type AppStoreItem,
  type ConfigDriftRecord,
  type DomainCertRecord,
  type FrpTunnelRecord,
  readPlatformV1Dataset,
  type TopologyEdge,
  type TopologyNode,
  updatePlatformV1Dataset,
} from '../../../core/platform-store';
import {
  type DeviceNode,
  readWorkbenchDataset,
  updateWorkbenchDataset,
} from '../../../core/workbench-store';
import { infrastructureKeys } from './query-keys';

export interface InfrastructureHubPayload {
  devices: DeviceNode[];
  tunnels: FrpTunnelRecord[];
  domains: DomainCertRecord[];
  apps: AppStoreItem[];
  topologyNodes: TopologyNode[];
  topologyEdges: TopologyEdge[];
  drifts: ConfigDriftRecord[];
}

/** Fetches workspace devices, frp tunnels, HTTPS domains, app store, topology, and drift alerts. */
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
        apps: plat.appStore,
        topologyNodes: plat.topologyNodes,
        topologyEdges: plat.topologyEdges,
        drifts: plat.configDrifts,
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

/** Resolves an SSH-originated configuration drift by adopting actual state or restoring expected state. */
export function useResolveConfigDrift(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      driftId,
      action,
    }: {
      driftId: string;
      action: 'adopted' | 'restored';
    }) => {
      let resourceName = '';
      let host = '';
      updatePlatformV1Dataset((draft) => {
        const drift = draft.configDrifts.find((d) => d.id === driftId);
        if (!drift) return;
        drift.status = action;
        resourceName = drift.resourceName;
        host = drift.host;
      });
      if (resourceName) {
        updateWorkbenchDataset((wb) => {
          wb.timeline.unshift({
            id: `evt_01j8${Math.random().toString(36).slice(2, 6)}`,
            dateGroup: '今天 · 2026-12-29',
            time: '刚刚',
            opId: driftId,
            title:
              action === 'adopted'
                ? `采纳实际 SSH 配置变更：${resourceName}`
                : `恢复面板预期配置：${resourceName}`,
            type: 'device',
            result: 'ok',
            resultLabel: action === 'adopted' ? '已采纳' : '已恢复',
            projectId: 'prj_01j8m2p',
            projectName: 'MailPulse',
            device: host,
            actor: '小克',
            member: '小克',
            redactedPayload: `DRIFT id=${driftId} action=${action} host=${host}`,
            chain: [
              {
                step: '人工差异核对',
                status: 'ok',
                time: '刚刚',
                detail: action === 'adopted' ? '同步实际值至面板基线' : '已安全恢复至面板预期配置',
              },
            ],
          });
        });
      }
    },
    onSuccess: () => {
      // Cross-module invalidation updates Operation Timeline audit records.
      void queryClient.invalidateQueries({ queryKey: [workspaceId] });
    },
  });
}

/** Installs an optional v1.0 app-store component on demand (keeping 2C2G footprint lean). */
export function useInstallAppStoreItem(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (appId: string) => {
      updatePlatformV1Dataset((draft) => {
        const app = draft.appStore.find((a) => a.id === appId);
        if (!app) return;
        app.installed = true;
        app.running = true;
        app.memoryMb = app.id === 'app_gitea' ? 135 : 190;
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: infrastructureKeys.hub(workspaceId) });
    },
  });
}
