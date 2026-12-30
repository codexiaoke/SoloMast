import { useEffect, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useRotateSecretRef,
  useSettingsHub,
  useToggleServiceConnection,
} from '../../api/use-settings';
import { ConfigsPanel, ConnectionsPanel, SecretsPanel } from './sections/governance-panels';

export type SettingsTab = 'connections' | 'secrets' | 'configs';

const VIEW_TITLES: Record<SettingsTab, string> = {
  connections: '服务连接',
  secrets: '密钥管理',
  configs: '配置中心',
};

export interface SettingsHubPageProps {
  initialTab?: SettingsTab;
}

/** Focused governance views driven directly by the L2 sidebar without duplicate page tabs. */
export function SettingsHubPage({ initialTab = 'connections' }: SettingsHubPageProps) {
  const { workspace } = useWorkspace();
  const showToast = useToastStore((s) => s.show);
  const [tab, setTab] = useState<SettingsTab>(initialTab);

  // Sync active settings panel with L2 contextual sidebar selection.
  useEffect(() => {
    setTab(initialTab);
  }, [initialTab]);

  const hub = useSettingsHub(workspace.id);
  const rotateSecret = useRotateSecretRef(workspace.id);
  const toggleConnection = useToggleServiceConnection(workspace.id);

  return (
    <PageShell title={VIEW_TITLES[tab]}>
      {tab === 'connections' ? (
        <ConnectionsPanel
          connections={hub.data?.connections ?? []}
          onToggleConnection={(id, name, impacted) =>
            toggleConnection.mutate(id, {
              onSuccess: () => showToast(`已更新「${name}」状态（关联 ${impacted} 项资源）`),
            })
          }
        />
      ) : null}

      {tab === 'secrets' ? (
        <SecretsPanel
          secrets={hub.data?.secrets ?? []}
          onRotateSecret={(id, refKey) =>
            rotateSecret.mutate(id, {
              onSuccess: () => showToast(`已轮换密钥引用 ${refKey}`),
            })
          }
        />
      ) : null}

      {tab === 'configs' ? (
        <ConfigsPanel
          configs={hub.data?.configs ?? []}
          onPreflightConfig={(key) => showToast(`已生成 ${key} 变更预演`)}
        />
      ) : null}
    </PageShell>
  );
}
