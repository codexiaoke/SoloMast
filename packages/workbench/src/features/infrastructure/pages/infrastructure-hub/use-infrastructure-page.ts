import { useNavigate } from '@tanstack/react-router';
import { useEffect, useState } from 'react';

import type { FrpTunnelRecord } from '../../../../core/platform-store';
import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useInfrastructureHub,
  useInstallAppStoreItem,
  useResolveConfigDrift,
  useUpdateFrpTunnel,
} from '../../api/use-infrastructure';

export type InfrastructureTab = 'apps' | 'frp' | 'domains' | 'topology' | 'drift';

/** Orchestrates App Store, websites/frp, interactive topology, and SSH config drift views. */
export function useInfrastructurePage(initialTab: InfrastructureTab = 'apps') {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [tab, setTabState] = useState<InfrastructureTab>(initialTab);
  const hub = useInfrastructureHub(workspace.id);
  const updateTunnel = useUpdateFrpTunnel(workspace.id);
  const resolveDrift = useResolveConfigDrift(workspace.id);
  const installApp = useInstallAppStoreItem(workspace.id);

  // Sync active infrastructure view whenever the L2 sidebar switches sub-pages.
  useEffect(() => {
    setTabState(initialTab);
  }, [initialTab]);

  const setTab = (next: InfrastructureTab) => {
    setTabState(next);
    void navigate({ to: '/infrastructure', search: { tab: next }, replace: true });
  };

  const handleUpdateTunnel = (
    tunnelId: string,
    tunnelName: string,
    patch: {
      accessPolicy?: FrpTunnelRecord['accessPolicy'];
      paused?: boolean;
      offlinePageEnabled?: boolean;
    },
  ) => {
    updateTunnel.mutate(
      { tunnelId, ...patch },
      {
        onSuccess: () => {
          if (patch.paused !== undefined) {
            showToast(patch.paused ? `已暂停 ${tunnelName}` : `已恢复 ${tunnelName}`);
          } else if (patch.accessPolicy) {
            showToast(`已更新 ${tunnelName} 权限为 ${patch.accessPolicy}`);
          } else if (patch.offlinePageEnabled !== undefined) {
            showToast(patch.offlinePageEnabled ? '已启用离线提示页' : '已关闭离线提示页');
          }
        },
      },
    );
  };

  const handleResolveDrift = (driftId: string, action: 'adopted' | 'restored') => {
    resolveDrift.mutate(
      { driftId, action },
      {
        onSuccess: () => showToast(action === 'adopted' ? '已采纳实际配置' : '已恢复预期配置'),
      },
    );
  };

  const handleInstallApp = (appId: string, appName: string) => {
    installApp.mutate(appId, {
      onSuccess: () => showToast(`已安装并启动 ${appName}`),
    });
  };

  const handleAppAction = (appName: string, actionLabel: string) => {
    showToast(`已对 ${appName} 发起「${actionLabel}」操作`);
  };

  return {
    tab,
    setTab,
    devices: hub.data?.devices ?? [],
    tunnels: hub.data?.tunnels ?? [],
    domains: hub.data?.domains ?? [],
    apps: hub.data?.apps ?? [],
    topologyNodes: hub.data?.topologyNodes ?? [],
    topologyEdges: hub.data?.topologyEdges ?? [],
    drifts: hub.data?.drifts ?? [],
    handleUpdateTunnel,
    handleResolveDrift,
    handleInstallApp,
    handleAppAction,
  };
}
