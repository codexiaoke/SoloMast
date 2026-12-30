import { formatApiError } from '@solomast/api-client';
import { useEffect, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { useCreateSecret, useDeleteSecret, useSecretsList } from '../../api/use-settings';
import { CreateSecretDialog } from './dialogs/create-secret-dialog';
import { SecretsPanel } from './sections/governance-panels';

export type SettingsTab = 'connections' | 'secrets' | 'configs';

const VIEW_TITLES: Record<SettingsTab, string> = {
  connections: '服务连接',
  secrets: '密钥管理',
  configs: '配置中心',
};

export interface SettingsHubPageProps {
  initialTab?: SettingsTab;
}

/** Focused governance views: real Secret Vault plus clean placeholders for unbuilt tabs. */
export function SettingsHubPage({ initialTab = 'secrets' }: SettingsHubPageProps) {
  const { workspace } = useWorkspace();
  const showToast = useToastStore((s) => s.show);
  const [tab, setTab] = useState<SettingsTab>(initialTab);
  const [createOpen, setCreateOpen] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  useEffect(() => {
    setTab(initialTab);
  }, [initialTab]);

  const secretsQuery = useSecretsList(workspace.id);
  const createSecret = useCreateSecret(workspace.id);
  const deleteSecret = useDeleteSecret(workspace.id);

  return (
    <PageShell title={VIEW_TITLES[tab]}>
      {tab === 'connections' ? (
        <NotConnectedState
          title="服务连接暂未接入"
          description="外部 DNS、对象存储与通知渠道连接配置尚未接入后端。"
          actionLabel="前往密钥管理"
          onAction={() => setTab('secrets')}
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
        <NotConnectedState
          title="配置中心暂未接入"
          description="全局默认、设备级与项目级分层配置管理尚未接入后端。"
          actionLabel="前往密钥管理"
          onAction={() => setTab('secrets')}
        />
      ) : null}
    </PageShell>
  );
}
