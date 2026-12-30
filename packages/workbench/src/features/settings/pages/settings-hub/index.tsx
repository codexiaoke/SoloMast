import { formatApiError } from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useCreateSecret,
  useDeleteSecret,
  useSecretsList,
  useSettingsHub,
  useToggleServiceConnection,
} from '../../api/use-settings';
import { CreateSecretDialog } from './dialogs/create-secret-dialog';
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
  const [createOpen, setCreateOpen] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  // Sync active settings panel with L2 contextual sidebar selection.
  useEffect(() => {
    setTab(initialTab);
  }, [initialTab]);

  const hub = useSettingsHub(workspace.id);
  const secretsQuery = useSecretsList(workspace.id);
  const createSecret = useCreateSecret(workspace.id);
  const deleteSecret = useDeleteSecret(workspace.id);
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
        <>
          <SecretsPanel
            secrets={secretsQuery.data ?? []}
            loadingSecrets={secretsQuery.isLoading}
            deletingSecretId={deletingId}
            onOpenCreateSecret={() => setCreateOpen(true)}
            onDeleteSecret={(id, name) => {
              setDeletingId(id);
              deleteSecret.mutate(id, {
                onSuccess: () => showToast(`已删除密钥「${name}」`),
                onError: (err) => showToast(formatApiError(err, '删除密钥失败')),
                onSettled: () => setDeletingId(null),
              });
            }}
          />
          <CreateSecretDialog
            open={createOpen}
            submitting={createSecret.isPending}
            onClose={() => setCreateOpen(false)}
            onSubmit={(body) => {
              createSecret.mutate(body, {
                onSuccess: (created) => {
                  setCreateOpen(false);
                  showToast(`已加密保存密钥「${created.name}」（${created.hint}）`);
                },
                onError: (err) => showToast(formatApiError(err, '创建密钥失败')),
              });
            }}
          />
        </>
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
